package db

import "database/sql"

type ReaderBookmark struct {
	ID    string `json:"id,omitempty"`
	Page  int    `json:"page"`
	Verse string `json:"verse"`
}

// PencilStyle values are shared with the reader and validated by the server.
const (
	PencilStyleUnderline = "underline"
	PencilStyleHighlight = "highlight"
	PencilColorInk       = "ink"
)

// PencilVerse is one marked verse with its chosen style and colour.
type PencilVerse struct {
	Verse string `json:"verse"`
	Style string `json:"style"`
	Color string `json:"color"`
}

// PencilWord is one explicit per-word pencil state inside an account.
type PencilWord struct {
	Key    string `json:"key"`
	Marked bool   `json:"marked"`
	Style  string `json:"style"`
	Color  string `json:"color"`
}

// ReaderPencil mirrors the browser pencil layer: marked verses plus explicit
// per-word overrides. A false override removes one word from a marked verse.
type ReaderPencil struct {
	Verses []PencilVerse `json:"verses"`
	Words  []PencilWord  `json:"words"`
}

type ReaderState struct {
	Bookmarks []ReaderBookmark `json:"bookmarks"`
	Page      int              `json:"page"`
	Pencil    ReaderPencil     `json:"pencil"`
}

func (s *Store) ReaderState(user string) (ReaderState, error) {
	state := ReaderState{Bookmarks: []ReaderBookmark{}, Pencil: ReaderPencil{Verses: []PencilVerse{}, Words: []PencilWord{}}}
	rows, err := s.db.Query(`SELECT page, verse FROM reader_bookmarks WHERE user_id = ? ORDER BY page, verse`, user)
	if err != nil {
		return state, err
	}
	defer rows.Close()
	for rows.Next() {
		var b ReaderBookmark
		if err = rows.Scan(&b.Page, &b.Verse); err != nil {
			return state, err
		}
		state.Bookmarks = append(state.Bookmarks, b)
	}
	if err = rows.Err(); err != nil {
		return state, err
	}
	if err = s.readerPencil(user, &state.Pencil); err != nil {
		return state, err
	}
	err = s.db.QueryRow(`SELECT page FROM reader_positions WHERE user_id = ?`, user).Scan(&state.Page)
	if err == sql.ErrNoRows {
		err = nil
	}
	return state, err
}

// ImportReaderState is idempotent per user and browser installation, including retries.
func (s *Store) ImportReaderState(user, client string, bookmarks []ReaderBookmark, page int) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, b := range bookmarks {
		result, err := tx.Exec(`INSERT OR IGNORE INTO reader_imports(user_id, client_id) VALUES (?, ?)`, user, client+":"+b.ID)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 0 {
			if _, err = tx.Exec(`INSERT OR IGNORE INTO reader_bookmarks(user_id,page,verse) VALUES(?,?,?)`, user, b.Page, b.Verse); err != nil {
				return err
			}
		}
	}
	if page != 0 {
		result, err := tx.Exec(`INSERT OR IGNORE INTO reader_imports(user_id, client_id) VALUES (?, ?)`, user, client+":position")
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 0 {
			if _, err = tx.Exec(`INSERT OR IGNORE INTO reader_positions(user_id,page) VALUES(?,?)`, user, page); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
func (s *Store) AddReaderBookmark(user string, b ReaderBookmark) error {
	_, err := s.db.Exec(`INSERT OR IGNORE INTO reader_bookmarks(user_id,page,verse) VALUES(?,?,?)`, user, b.Page, b.Verse)
	return err
}
func (s *Store) DeleteReaderBookmark(user string, b ReaderBookmark) error {
	_, err := s.db.Exec(`DELETE FROM reader_bookmarks WHERE user_id=? AND page=? AND verse=?`, user, b.Page, b.Verse)
	return err
}
func (s *Store) SetReaderPosition(user string, page int) error {
	_, err := s.db.Exec(`INSERT INTO reader_positions(user_id,page) VALUES(?,?) ON CONFLICT(user_id) DO UPDATE SET page=excluded.page`, user, page)
	return err
}

func (s *Store) readerPencil(user string, pencil *ReaderPencil) error {
	rows, err := s.db.Query(`SELECT verse, style, color FROM reader_pencil_verses WHERE user_id = ? ORDER BY verse`, user)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var verse PencilVerse
		if err = rows.Scan(&verse.Verse, &verse.Style, &verse.Color); err != nil {
			return err
		}
		pencil.Verses = append(pencil.Verses, verse)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	words, err := s.db.Query(`SELECT word_key, marked, style, color FROM reader_pencil_words WHERE user_id = ? ORDER BY word_key`, user)
	if err != nil {
		return err
	}
	defer words.Close()
	for words.Next() {
		var word PencilWord
		if err = words.Scan(&word.Key, &word.Marked, &word.Style, &word.Color); err != nil {
			return err
		}
		pencil.Words = append(pencil.Words, word)
	}
	return words.Err()
}

// SetPencilVerse marks or clears a whole verse for one account. Toggling a
// verse also clears its explicit per-word states, matching the reader model.
func (s *Store) SetPencilVerse(user, verse, style, color string, marked bool) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`DELETE FROM reader_pencil_words WHERE user_id=? AND word_key LIKE ?`, user, verse+":%"); err != nil {
		return err
	}
	if marked {
		_, err = tx.Exec(`INSERT INTO reader_pencil_verses(user_id,verse,style,color) VALUES(?,?,?,?) ON CONFLICT(user_id,verse) DO UPDATE SET style=excluded.style, color=excluded.color`, user, verse, style, color)
	} else {
		_, err = tx.Exec(`DELETE FROM reader_pencil_verses WHERE user_id=? AND verse=?`, user, verse)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// SetPencilWord stores an explicit per-word state, including clearing one word
// inside a marked verse.
func (s *Store) SetPencilWord(user, key, style, color string, marked bool) error {
	value := 0
	if marked {
		value = 1
	}
	_, err := s.db.Exec(`INSERT INTO reader_pencil_words(user_id,word_key,marked,style,color) VALUES(?,?,?,?,?) ON CONFLICT(user_id,word_key) DO UPDATE SET marked=excluded.marked, style=excluded.style, color=excluded.color`, user, key, value, style, color)
	return err
}

// ImportReaderPencil adds marks from a guest browser to an account. It is
// idempotent per user, browser installation, and mark, and it never removes an
// existing account mark or flips an explicit per-word state.
func (s *Store) ImportReaderPencil(user, client string, verses []PencilVerse, words []PencilWord) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, verse := range verses {
		result, err := tx.Exec(`INSERT OR IGNORE INTO reader_imports(user_id, client_id) VALUES (?, ?)`, user, client+":pencil-verse:"+verse.Verse)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 0 {
			if _, err = tx.Exec(`INSERT OR IGNORE INTO reader_pencil_verses(user_id,verse,style,color) VALUES(?,?,?,?)`, user, verse.Verse, verse.Style, verse.Color); err != nil {
				return err
			}
		}
	}
	for _, word := range words {
		result, err := tx.Exec(`INSERT OR IGNORE INTO reader_imports(user_id, client_id) VALUES (?, ?)`, user, client+":pencil-word:"+word.Key)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 0 {
			if _, err = tx.Exec(`INSERT OR IGNORE INTO reader_pencil_words(user_id,word_key,marked,style,color) VALUES(?,?,1,?,?)`, user, word.Key, word.Style, word.Color); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
