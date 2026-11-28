package db

import "database/sql"

type ReaderBookmark struct {
	ID    string `json:"id,omitempty"`
	Page  int    `json:"page"`
	Verse string `json:"verse"`
}

type ReaderState struct {
	Bookmarks []ReaderBookmark `json:"bookmarks"`
	Page      int              `json:"page"`
}

func (s *Store) ReaderState(user string) (ReaderState, error) {
	state := ReaderState{Bookmarks: []ReaderBookmark{}}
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
