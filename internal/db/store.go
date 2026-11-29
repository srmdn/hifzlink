package db

import (
	"database/sql"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

type Relation struct {
	ID         int64
	Ayah1Surah int
	Ayah1Ayah  int
	Ayah2Surah int
	Ayah2Ayah  int
	Note       string
	Category   string
	Highlights string // JSON: {"ayah1":[0,2],"ayah2":[1,3]}
	UpdatedAt  string
	Source     string // "seed", "manual", or "auto"
	Reviewed   bool
}

type Collection struct {
	ID          int64
	UserID      string
	Name        string
	Description string
	CreatedAt   string
	ItemCount   int
}

type CollectionItem struct {
	ID         int64
	Collection int64
	ItemType   string
	Ayah1Surah int
	Ayah1Ayah  int
	Ayah2Surah int
	Ayah2Ayah  int
	Note       string
	CreatedAt  string
	Mastered   bool
}

type RecentCollectionItem struct {
	CollectionItem
	CollectionName string
}

type User struct {
	ID        string
	Email     string
	Name      string
	CreatedAt string
	LastLogin string
}

type AdminUser struct {
	Email          string
	Name           string
	CreatedAt      string
	LastLogin      string
	Collections    int
	SavedItems     int
	ActiveSessions int
}

type AdminUserSummary struct {
	Users          int
	ActiveSessions int
	Collections    int
	SavedItems     int
}

// Session represents a HifzLink session created after external identity verification.
type Session struct {
	ID        string
	UserID    string
	Provider  string
	Email     string
	Name      string
	ExpiresAt int64
	CreatedAt string
}

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if _, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS reader_bookmarks (
        user_id TEXT NOT NULL, page INTEGER NOT NULL, verse TEXT NOT NULL DEFAULT '',
        PRIMARY KEY(user_id, page, verse)
    );
    CREATE TABLE IF NOT EXISTS reader_positions (user_id TEXT PRIMARY KEY, page INTEGER NOT NULL);
    CREATE TABLE IF NOT EXISTS reader_imports (user_id TEXT NOT NULL, client_id TEXT NOT NULL, PRIMARY KEY(user_id, client_id));
    CREATE TABLE IF NOT EXISTS reader_pencil_verses (user_id TEXT NOT NULL, verse TEXT NOT NULL, style TEXT NOT NULL DEFAULT 'underline', color TEXT NOT NULL DEFAULT 'ink', PRIMARY KEY(user_id, verse));
    CREATE TABLE IF NOT EXISTS reader_pencil_words (user_id TEXT NOT NULL, word_key TEXT NOT NULL, marked INTEGER NOT NULL, style TEXT NOT NULL DEFAULT 'underline', color TEXT NOT NULL DEFAULT 'ink', PRIMARY KEY(user_id, word_key));
	CREATE TABLE IF NOT EXISTS relations (
		id INTEGER PRIMARY KEY,
		ayah1_surah INTEGER NOT NULL,
		ayah1_ayah INTEGER NOT NULL,
		ayah2_surah INTEGER NOT NULL,
		ayah2_ayah INTEGER NOT NULL,
		note TEXT,
		UNIQUE(ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah)
	);
	CREATE INDEX IF NOT EXISTS idx_relations_ayah1 ON relations (ayah1_surah, ayah1_ayah);
	CREATE INDEX IF NOT EXISTS idx_relations_ayah2 ON relations (ayah2_surah, ayah2_ayah);

	CREATE TABLE IF NOT EXISTS curation_candidates (
		id INTEGER PRIMARY KEY,
		ayah1_surah INTEGER NOT NULL,
		ayah1_ayah INTEGER NOT NULL,
		ayah2_surah INTEGER NOT NULL,
		ayah2_ayah INTEGER NOT NULL,
		suggested_category TEXT NOT NULL DEFAULT '',
		category_confidence TEXT NOT NULL DEFAULT '',
		category_basis TEXT NOT NULL DEFAULT '',
		review_priority TEXT NOT NULL DEFAULT 'exploratory',
		match_type TEXT NOT NULL DEFAULT '',
		phrase_len INTEGER NOT NULL DEFAULT 0,
		jaccard REAL NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'pending',
		category TEXT NOT NULL DEFAULT '',
		note TEXT NOT NULL DEFAULT '',
		internal_note TEXT NOT NULL DEFAULT '',
		relation_id INTEGER NOT NULL DEFAULT 0,
		manually_reviewed_at TEXT NOT NULL DEFAULT '',
		manually_reviewed_by TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		reviewed_at TEXT,
		UNIQUE(ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah)
	);
	CREATE INDEX IF NOT EXISTS idx_curation_candidates_status_priority ON curation_candidates (status, review_priority, ayah1_surah, ayah1_ayah);

	CREATE TABLE IF NOT EXISTS collections (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL UNIQUE,
		description TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS collection_items (
		id INTEGER PRIMARY KEY,
		collection_id INTEGER NOT NULL,
		item_type TEXT NOT NULL,
		ayah1_surah INTEGER NOT NULL,
		ayah1_ayah INTEGER NOT NULL,
		ayah2_surah INTEGER NOT NULL DEFAULT 0,
		ayah2_ayah INTEGER NOT NULL DEFAULT 0,
		note TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY(collection_id) REFERENCES collections(id) ON DELETE CASCADE,
		UNIQUE(collection_id, item_type, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah)
	);
	CREATE INDEX IF NOT EXISTS idx_collection_items_collection ON collection_items (collection_id);

	CREATE TABLE IF NOT EXISTS sessions (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		provider TEXT NOT NULL DEFAULT '',
		email TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL DEFAULT '',
		access_token TEXT NOT NULL,
		refresh_token TEXT NOT NULL DEFAULT '',
		expires_at INTEGER NOT NULL,
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_sessions_user_id ON sessions (user_id);

	CREATE TABLE IF NOT EXISTS users (
		id TEXT PRIMARY KEY,
		email TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL DEFAULT '',
		created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
		last_login_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
	);
	`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate relations table: %w", err)
	}

	for _, column := range []struct{ table, name string }{
		{"reader_pencil_verses", "style"},
		{"reader_pencil_verses", "color"},
		{"reader_pencil_words", "style"},
		{"reader_pencil_words", "color"},
	} {
		if err := ensureColumn(db, column.table, column.name, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s TEXT NOT NULL DEFAULT '%s'", column.table, column.name, map[string]string{"style": "underline", "color": "ink"}[column.name])); err != nil {
			_ = db.Close()
			return nil, err
		}
	}

	if err := ensureColumn(db, "relations", "category", "ALTER TABLE relations ADD COLUMN category TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "relations", "highlights", "ALTER TABLE relations ADD COLUMN highlights TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "relations", "updated_at", "ALTER TABLE relations ADD COLUMN updated_at TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.Exec(`UPDATE relations SET updated_at = CURRENT_TIMESTAMP WHERE COALESCE(updated_at, '') = ''`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill relations.updated_at: %w", err)
	}
	if err := ensureColumn(db, "relations", "source", "ALTER TABLE relations ADD COLUMN source TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Backfill: rows that existed before source tracking are all seed-originated.
	if _, err := db.Exec(`UPDATE relations SET source = 'seed' WHERE source = ''`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill relations.source: %w", err)
	}
	if err := ensureColumn(db, "relations", "reviewed", "ALTER TABLE relations ADD COLUMN reviewed INTEGER NOT NULL DEFAULT 0"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "curation_candidates", "internal_note", "ALTER TABLE curation_candidates ADD COLUMN internal_note TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	for _, column := range []struct{ name, definition string }{
		{"relation_id", "INTEGER NOT NULL DEFAULT 0"},
		{"manually_reviewed_at", "TEXT NOT NULL DEFAULT ''"},
		{"manually_reviewed_by", "TEXT NOT NULL DEFAULT ''"},
	} {
		if err := ensureColumn(db, "curation_candidates", column.name, "ALTER TABLE curation_candidates ADD COLUMN "+column.name+" "+column.definition); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	// Link earlier acceptances without changing their review decisions or notes.
	if _, err := db.Exec(`
		UPDATE curation_candidates SET relation_id = COALESCE((
			SELECT r.id FROM relations r
			WHERE r.ayah1_surah = curation_candidates.ayah1_surah
			AND r.ayah1_ayah = curation_candidates.ayah1_ayah
			AND r.ayah2_surah = curation_candidates.ayah2_surah
			AND r.ayah2_ayah = curation_candidates.ayah2_ayah
		), 0) WHERE status = 'accepted' AND relation_id = 0
	`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("link accepted curation candidates: %w", err)
	}
	// Manual-sourced pairs are inherently reviewed; seed pairs start unreviewed.
	if _, err := db.Exec(`UPDATE relations SET reviewed = 1 WHERE source = 'manual' AND reviewed = 0`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill relations.reviewed: %w", err)
	}
	if err := ensureColumn(db, "collections", "user_id", "ALTER TABLE collections ADD COLUMN user_id TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "collections", "created_at", "ALTER TABLE collections ADD COLUMN created_at TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "sessions", "provider", "ALTER TABLE sessions ADD COLUMN provider TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Legacy Quran Foundation user OAuth tokens are no longer used for sign-in.
	// Retain old session rows, but clear those credentials during migration.
	if _, err := db.Exec(`UPDATE sessions SET access_token = '', refresh_token = '' WHERE provider <> 'google'`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("clear legacy OAuth tokens: %w", err)
	}
	if err := ensureColumn(db, "collection_items", "created_at", "ALTER TABLE collection_items ADD COLUMN created_at TEXT NOT NULL DEFAULT ''"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := ensureColumn(db, "collection_items", "mastered", "ALTER TABLE collection_items ADD COLUMN mastered INTEGER NOT NULL DEFAULT 0"); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.Exec(`UPDATE collections SET created_at = CURRENT_TIMESTAMP WHERE COALESCE(created_at, '') = ''`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill collections.created_at: %w", err)
	}
	if _, err := db.Exec(`UPDATE collection_items SET created_at = CURRENT_TIMESTAMP WHERE COALESCE(created_at, '') = ''`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("backfill collection_items.created_at: %w", err)
	}

	// Migrate old thematic category values to 'other' — these are topics, not confusion patterns.
	if _, err := db.Exec(`UPDATE relations SET category = 'other' WHERE category IN ('maana', 'siyam', 'aqidah', 'adab')`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate legacy category values: %w", err)
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Add(rel Relation) (bool, error) {
	reviewed := 0
	if rel.Reviewed {
		reviewed = 1
	}
	res, err := s.db.Exec(`
	INSERT OR IGNORE INTO relations
		(ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, note, category, highlights, updated_at, source, reviewed)
	VALUES
		(?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, ?, ?)
	`, rel.Ayah1Surah, rel.Ayah1Ayah, rel.Ayah2Surah, rel.Ayah2Ayah, rel.Note, rel.Category, rel.Highlights, rel.Source, reviewed)
	if err != nil {
		return false, fmt.Errorf("insert relation: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("insert relation rows affected: %w", err)
	}
	return affected > 0, nil
}

func (s *Store) ByAyah(surah, ayah int) ([]Relation, error) {
	rows, err := s.db.Query(`
	SELECT id, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, COALESCE(note, ''), COALESCE(category, ''), COALESCE(highlights, ''), COALESCE(updated_at, ''), COALESCE(source, ''), reviewed
	FROM relations
	WHERE (ayah1_surah = ? AND ayah1_ayah = ?)
	   OR (ayah2_surah = ? AND ayah2_ayah = ?)
	ORDER BY ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah
	`, surah, ayah, surah, ayah)
	if err != nil {
		return nil, fmt.Errorf("query relations by ayah: %w", err)
	}
	defer rows.Close()

	return scanRelations(rows)
}

func (s *Store) BySurah(surah int) ([]Relation, error) {
	rows, err := s.db.Query(`
	SELECT id, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, COALESCE(note, ''), COALESCE(category, ''), COALESCE(highlights, ''), COALESCE(updated_at, ''), COALESCE(source, ''), reviewed
	FROM relations
	WHERE ayah1_surah = ? OR ayah2_surah = ?
	ORDER BY ayah1_ayah, ayah2_ayah
	`, surah, surah)
	if err != nil {
		return nil, fmt.Errorf("query relations by surah: %w", err)
	}
	defer rows.Close()

	return scanRelations(rows)
}

func (s *Store) All() ([]Relation, error) {
	rows, err := s.db.Query(`
	SELECT id, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, COALESCE(note, ''), COALESCE(category, ''), COALESCE(highlights, ''), COALESCE(updated_at, ''), COALESCE(source, ''), reviewed
	FROM relations
	ORDER BY ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah
	`)
	if err != nil {
		return nil, fmt.Errorf("query all relations: %w", err)
	}
	defer rows.Close()

	return scanRelations(rows)
}

func (s *Store) CountRelations() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM relations`).Scan(&n)
	return n, err
}

func (s *Store) DeleteByID(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin relation deletion: %w", err)
	}
	defer tx.Rollback()
	// SQLite may reuse a deleted row ID. Detach its review history so a later
	// unrelated relation cannot inherit the old candidate's private note.
	if _, err := tx.Exec(`UPDATE curation_candidates SET relation_id = 0 WHERE relation_id = ?`, id); err != nil {
		return fmt.Errorf("detach curation history: %w", err)
	}
	res, err := tx.Exec(`DELETE FROM relations WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete relation: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete relation rows affected: %w", err)
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}

func (s *Store) UpdateByID(rel Relation, reviewer ...string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin relation update: %w", err)
	}
	defer tx.Rollback()
	res, err := tx.Exec(`
	UPDATE relations
	SET ayah1_surah = ?, ayah1_ayah = ?, ayah2_surah = ?, ayah2_ayah = ?, note = ?, category = ?, highlights = ?, updated_at = CURRENT_TIMESTAMP, reviewed = 1
	WHERE id = ?
	`, rel.Ayah1Surah, rel.Ayah1Ayah, rel.Ayah2Surah, rel.Ayah2Ayah, rel.Note, rel.Category, rel.Highlights, rel.ID)
	if err != nil {
		return fmt.Errorf("update relation: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update relation rows affected: %w", err)
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	if err := recordCurationManualReview(tx, rel.ID, true, reviewerName(reviewer)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) SetReviewed(id int64, reviewed bool, reviewer ...string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin relation review: %w", err)
	}
	defer tx.Rollback()
	val := 0
	if reviewed {
		val = 1
	}
	res, err := tx.Exec(`UPDATE relations SET reviewed = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`, val, id)
	if err != nil {
		return fmt.Errorf("set reviewed: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("set reviewed rows affected: %w", err)
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	if err := recordCurationManualReview(tx, id, reviewed, reviewerName(reviewer)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CreateCollection(name, description, userID string) (int64, error) {
	res, err := s.db.Exec(`
	INSERT INTO collections (name, description, user_id, created_at) VALUES (?, ?, ?, CURRENT_TIMESTAMP)
	`, strings.TrimSpace(name), strings.TrimSpace(description), userID)
	if err != nil {
		return 0, fmt.Errorf("create collection: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create collection last insert id: %w", err)
	}
	return id, nil
}

func (s *Store) Collections(userID string) ([]Collection, error) {
	rows, err := s.db.Query(`
	SELECT c.id, c.name, COALESCE(c.description, ''), COALESCE(c.created_at, ''), COUNT(i.id)
	FROM collections AS c
	LEFT JOIN collection_items i ON i.collection_id = c.id
	WHERE c.user_id = ?
	GROUP BY c.id, c.name, c.description, c.created_at
	ORDER BY c.name
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query collections: %w", err)
	}
	defer rows.Close()

	out := make([]Collection, 0)
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.ItemCount); err != nil {
			return nil, fmt.Errorf("scan collection: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate collections: %w", err)
	}
	return out, nil
}

func (s *Store) CollectionByID(id int64, userID string) (Collection, error) {
	var c Collection
	err := s.db.QueryRow(`
	SELECT id, name, COALESCE(description, ''), COALESCE(created_at, '')
	FROM collections
	WHERE id = ? AND user_id = ?
	`, id, userID).Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return Collection{}, sql.ErrNoRows
		}
		return Collection{}, fmt.Errorf("query collection by id: %w", err)
	}
	return c, nil
}

func (s *Store) AddCollectionItem(item CollectionItem) (bool, error) {
	res, err := s.db.Exec(`
	INSERT OR IGNORE INTO collection_items
		(collection_id, item_type, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, note, created_at)
	VALUES
		(?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
	`, item.Collection, item.ItemType, item.Ayah1Surah, item.Ayah1Ayah, item.Ayah2Surah, item.Ayah2Ayah, strings.TrimSpace(item.Note))
	if err != nil {
		return false, fmt.Errorf("add collection item: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("add collection item rows affected: %w", err)
	}
	return affected > 0, nil
}

func (s *Store) CollectionItems(collectionID int64) ([]CollectionItem, error) {
	rows, err := s.db.Query(`
	SELECT id, collection_id, item_type, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, COALESCE(note, ''), COALESCE(created_at, ''), COALESCE(mastered, 0)
	FROM collection_items
	WHERE collection_id = ?
	ORDER BY id DESC
	`, collectionID)
	if err != nil {
		return nil, fmt.Errorf("query collection items: %w", err)
	}
	defer rows.Close()

	out := make([]CollectionItem, 0)
	for rows.Next() {
		var item CollectionItem
		var mastered int
		if err := rows.Scan(&item.ID, &item.Collection, &item.ItemType, &item.Ayah1Surah, &item.Ayah1Ayah, &item.Ayah2Surah, &item.Ayah2Ayah, &item.Note, &item.CreatedAt, &mastered); err != nil {
			return nil, fmt.Errorf("scan collection item: %w", err)
		}
		item.Mastered = mastered == 1
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate collection items: %w", err)
	}
	return out, nil
}

func (s *Store) DeleteCollectionItem(itemID int64) error {
	res, err := s.db.Exec(`DELETE FROM collection_items WHERE id = ?`, itemID)
	if err != nil {
		return fmt.Errorf("delete collection item: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete collection item rows affected: %w", err)
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteCollectionItemForUser(itemID int64, userID string) error {
	res, err := s.db.Exec(`
	DELETE FROM collection_items
	WHERE id = ? AND collection_id IN (SELECT id FROM collections WHERE user_id = ?)
	`, itemID, userID)
	if err != nil {
		return fmt.Errorf("delete collection item: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete collection item rows affected: %w", err)
	}
	if affected == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) RecentCollections(limit int, userID string) ([]Collection, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := s.db.Query(`
	SELECT c.id, c.name, COALESCE(c.description, ''), COALESCE(c.created_at, ''), COUNT(i.id)
	FROM collections AS c
	LEFT JOIN collection_items i ON i.collection_id = c.id
	WHERE c.user_id = ?
	GROUP BY c.id, c.name, c.description, c.created_at
	ORDER BY datetime(c.created_at) DESC, c.id DESC
	LIMIT ?
	`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent collections: %w", err)
	}
	defer rows.Close()

	out := make([]Collection, 0)
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.ItemCount); err != nil {
			return nil, fmt.Errorf("scan recent collection: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent collections: %w", err)
	}
	return out, nil
}

func (s *Store) RecentCollectionItems(limit int, userID string) ([]RecentCollectionItem, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.Query(`
	SELECT
		ci.id,
		ci.collection_id,
		ci.item_type,
		ci.ayah1_surah,
		ci.ayah1_ayah,
		ci.ayah2_surah,
		ci.ayah2_ayah,
		COALESCE(ci.note, ''),
		COALESCE(ci.created_at, ''),
		COALESCE(ci.mastered, 0),
		c.name
	FROM collection_items ci
	INNER JOIN collections c ON c.id = ci.collection_id
	WHERE c.user_id = ?
	ORDER BY datetime(ci.created_at) DESC, ci.id DESC
	LIMIT ?
	`, userID, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent collection items: %w", err)
	}
	defer rows.Close()

	out := make([]RecentCollectionItem, 0)
	for rows.Next() {
		var item RecentCollectionItem
		var mastered int
		if err := rows.Scan(
			&item.ID,
			&item.Collection,
			&item.ItemType,
			&item.Ayah1Surah,
			&item.Ayah1Ayah,
			&item.Ayah2Surah,
			&item.Ayah2Ayah,
			&item.Note,
			&item.CreatedAt,
			&mastered,
			&item.CollectionName,
		); err != nil {
			return nil, fmt.Errorf("scan recent collection item: %w", err)
		}
		item.Mastered = mastered == 1
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recent collection items: %w", err)
	}
	return out, nil
}

// CountSavedPairs returns the total number of relation-type items saved by a user across all collections.
func (s *Store) CountSavedPairs(userID string) (int, error) {
	var count int
	err := s.db.QueryRow(`
	SELECT COUNT(*)
	FROM collection_items ci
	INNER JOIN collections c ON c.id = ci.collection_id
	WHERE c.user_id = ? AND ci.item_type = 'relation'
	`, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count saved pairs: %w", err)
	}
	return count, nil
}

// RelationCountBySurah returns a map of surah number → distinct relation count.
// A relation is counted for a surah if either ayah belongs to it.
func (s *Store) RelationCountBySurah() (map[int]int, error) {
	rows, err := s.db.Query(`
	SELECT surah, COUNT(DISTINCT id) FROM (
		SELECT id, ayah1_surah AS surah FROM relations
		UNION ALL
		SELECT id, ayah2_surah AS surah FROM relations
	) t GROUP BY surah
	`)
	if err != nil {
		return nil, fmt.Errorf("relation count by surah: %w", err)
	}
	defer rows.Close()
	out := make(map[int]int)
	for rows.Next() {
		var surah, count int
		if err := rows.Scan(&surah, &count); err != nil {
			return nil, fmt.Errorf("scan surah count: %w", err)
		}
		out[surah] = count
	}
	return out, rows.Err()
}

func (s *Store) ByID(id int64) (Relation, bool, error) {
	var rel Relation
	err := s.db.QueryRow(`
	SELECT id, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, COALESCE(note, ''), COALESCE(category, ''), COALESCE(highlights, ''), COALESCE(updated_at, ''), COALESCE(source, ''), reviewed
	FROM relations WHERE id = ?
	`, id).Scan(
		&rel.ID, &rel.Ayah1Surah, &rel.Ayah1Ayah, &rel.Ayah2Surah, &rel.Ayah2Ayah,
		&rel.Note, &rel.Category, &rel.Highlights, &rel.UpdatedAt, &rel.Source, &rel.Reviewed,
	)
	if err == sql.ErrNoRows {
		return Relation{}, false, nil
	}
	if err != nil {
		return Relation{}, false, fmt.Errorf("query relation by id: %w", err)
	}
	return rel, true, nil
}

func (s *Store) ByPair(s1, y1, s2, y2 int) (Relation, bool, error) {
	var rel Relation
	err := s.db.QueryRow(`
	SELECT id, ayah1_surah, ayah1_ayah, ayah2_surah, ayah2_ayah, COALESCE(note, ''), COALESCE(category, ''), COALESCE(highlights, ''), COALESCE(updated_at, ''), COALESCE(source, ''), reviewed
	FROM relations
	WHERE (ayah1_surah = ? AND ayah1_ayah = ? AND ayah2_surah = ? AND ayah2_ayah = ?)
	   OR (ayah1_surah = ? AND ayah1_ayah = ? AND ayah2_surah = ? AND ayah2_ayah = ?)
	LIMIT 1
	`, s1, y1, s2, y2, s2, y2, s1, y1).Scan(
		&rel.ID, &rel.Ayah1Surah, &rel.Ayah1Ayah, &rel.Ayah2Surah, &rel.Ayah2Ayah,
		&rel.Note, &rel.Category, &rel.Highlights, &rel.UpdatedAt, &rel.Source, &rel.Reviewed,
	)
	if err == sql.ErrNoRows {
		return Relation{}, false, nil
	}
	if err != nil {
		return Relation{}, false, fmt.Errorf("query relation by pair: %w", err)
	}
	return rel, true, nil
}

func scanRelations(rows *sql.Rows) ([]Relation, error) {
	out := make([]Relation, 0)
	for rows.Next() {
		var rel Relation
		if err := rows.Scan(&rel.ID, &rel.Ayah1Surah, &rel.Ayah1Ayah, &rel.Ayah2Surah, &rel.Ayah2Ayah, &rel.Note, &rel.Category, &rel.Highlights, &rel.UpdatedAt, &rel.Source, &rel.Reviewed); err != nil {
			return nil, fmt.Errorf("scan relation: %w", err)
		}
		out = append(out, rel)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate relations: %w", err)
	}
	return out, nil
}

// FindSavedRelation returns the first collection_item of type "relation" for the given user
// matching the pair in either order. Returns (item, true, nil) if found.
func (s *Store) FindSavedRelation(userID string, s1, a1, s2, a2 int) (CollectionItem, bool, error) {
	var item CollectionItem
	var mastered int
	err := s.db.QueryRow(`
	SELECT ci.id, ci.collection_id, ci.item_type, ci.ayah1_surah, ci.ayah1_ayah, ci.ayah2_surah, ci.ayah2_ayah,
	       COALESCE(ci.note, ''), COALESCE(ci.created_at, ''), COALESCE(ci.mastered, 0)
	FROM collection_items ci
	INNER JOIN collections c ON c.id = ci.collection_id
	WHERE c.user_id = ?
	  AND ci.item_type = 'relation'
	  AND (
	    (ci.ayah1_surah = ? AND ci.ayah1_ayah = ? AND ci.ayah2_surah = ? AND ci.ayah2_ayah = ?)
	    OR
	    (ci.ayah1_surah = ? AND ci.ayah1_ayah = ? AND ci.ayah2_surah = ? AND ci.ayah2_ayah = ?)
	  )
	LIMIT 1
	`, userID, s1, a1, s2, a2, s2, a2, s1, a1).Scan(
		&item.ID, &item.Collection, &item.ItemType,
		&item.Ayah1Surah, &item.Ayah1Ayah, &item.Ayah2Surah, &item.Ayah2Ayah,
		&item.Note, &item.CreatedAt, &mastered,
	)
	if err == sql.ErrNoRows {
		return CollectionItem{}, false, nil
	}
	if err != nil {
		return CollectionItem{}, false, fmt.Errorf("find saved relation: %w", err)
	}
	item.Mastered = mastered == 1
	return item, true, nil
}

// ToggleMastered flips the mastered flag on a collection item owned by the given user.
func (s *Store) ToggleMastered(itemID int64, userID string) error {
	_, err := s.db.Exec(`
	UPDATE collection_items
	SET mastered = CASE WHEN mastered = 0 THEN 1 ELSE 0 END
	WHERE id = ? AND collection_id IN (SELECT id FROM collections WHERE user_id = ?)
	`, itemID, userID)
	if err != nil {
		return fmt.Errorf("toggle mastered: %w", err)
	}
	return nil
}

func ensureColumn(db *sql.DB, table, column, alterSQL string) error {
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return fmt.Errorf("check schema for %s.%s: %w", table, column, err)
	}
	defer rows.Close()

	for rows.Next() {
		var cid int
		var name, colType string
		var notNull int
		var defaultValue any
		var pk int
		if err := rows.Scan(&cid, &name, &colType, &notNull, &defaultValue, &pk); err != nil {
			return fmt.Errorf("scan schema for %s.%s: %w", table, column, err)
		}
		if strings.EqualFold(name, column) {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate schema for %s.%s: %w", table, column, err)
	}

	if _, err := db.Exec(alterSQL); err != nil {
		return fmt.Errorf("migrate %s.%s: %w", table, column, err)
	}
	return nil
}

func (s *Store) CreateSession(sess Session) error {
	_, err := s.db.Exec(`
	INSERT OR REPLACE INTO sessions (id, user_id, provider, email, name, access_token, refresh_token, expires_at, created_at)
	VALUES (?, ?, ?, ?, ?, '', '', ?, CURRENT_TIMESTAMP)
	`, sess.ID, sess.UserID, sess.Provider, sess.Email, sess.Name, sess.ExpiresAt)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// CreateGoogleLogin stores a Google identity and its HifzLink session without
// retaining Google's OAuth tokens after the user profile has been fetched.
func (s *Store) CreateGoogleLogin(user User, sess Session) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin Google login transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`
		INSERT INTO users (id, email, name, created_at, last_login_at)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)
		ON CONFLICT(id) DO UPDATE SET
			email = excluded.email,
			name = excluded.name,
			last_login_at = CURRENT_TIMESTAMP
	`, user.ID, user.Email, user.Name); err != nil {
		return fmt.Errorf("store Google user: %w", err)
	}

	if _, err := tx.Exec(`
		INSERT INTO sessions (id, user_id, provider, email, name, access_token, refresh_token, expires_at, created_at)
		VALUES (?, ?, 'google', ?, ?, '', '', ?, CURRENT_TIMESTAMP)
	`, sess.ID, user.ID, user.Email, user.Name, sess.ExpiresAt); err != nil {
		return fmt.Errorf("store Google session: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit Google login: %w", err)
	}
	return nil
}

// AdminUsers returns account metadata and aggregate usage, never saved notes or tokens.
func (s *Store) AdminUsers(limit int) ([]AdminUser, AdminUserSummary, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var summary AdminUserSummary
	if err := s.db.QueryRow(`
		SELECT
			(SELECT COUNT(*) FROM users),
			(SELECT COUNT(*) FROM sessions WHERE provider = 'google' AND expires_at >= strftime('%s', 'now')),
			(SELECT COUNT(*) FROM collections WHERE user_id IN (SELECT id FROM users)),
			(SELECT COUNT(*) FROM collection_items i JOIN collections c ON c.id = i.collection_id WHERE c.user_id IN (SELECT id FROM users))
	`).Scan(&summary.Users, &summary.ActiveSessions, &summary.Collections, &summary.SavedItems); err != nil {
		return nil, AdminUserSummary{}, fmt.Errorf("count admin user summary: %w", err)
	}
	rows, err := s.db.Query(`
		SELECT u.email, u.name, u.created_at, u.last_login_at,
			(SELECT COUNT(*) FROM collections c WHERE c.user_id = u.id),
			(SELECT COUNT(*) FROM collection_items i JOIN collections c ON c.id = i.collection_id WHERE c.user_id = u.id),
			(SELECT COUNT(*) FROM sessions ss WHERE ss.user_id = u.id AND ss.provider = 'google' AND ss.expires_at >= strftime('%s', 'now'))
		FROM users u
		ORDER BY u.last_login_at DESC, u.email COLLATE NOCASE
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, AdminUserSummary{}, fmt.Errorf("query admin users: %w", err)
	}
	defer rows.Close()

	users := make([]AdminUser, 0)
	for rows.Next() {
		var user AdminUser
		if err := rows.Scan(&user.Email, &user.Name, &user.CreatedAt, &user.LastLogin, &user.Collections, &user.SavedItems, &user.ActiveSessions); err != nil {
			return nil, AdminUserSummary{}, fmt.Errorf("scan admin user: %w", err)
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, AdminUserSummary{}, fmt.Errorf("iterate admin users: %w", err)
	}
	return users, summary, nil
}

func (s *Store) SessionByID(id string) (Session, error) {
	var sess Session
	err := s.db.QueryRow(`
	SELECT id, user_id, provider, email, name, expires_at, COALESCE(created_at, '')
	FROM sessions WHERE id = ?
	`, id).Scan(&sess.ID, &sess.UserID, &sess.Provider, &sess.Email, &sess.Name, &sess.ExpiresAt, &sess.CreatedAt)
	if err != nil {
		return Session{}, fmt.Errorf("session by id: %w", err)
	}
	return sess, nil
}

func (s *Store) DeleteSession(id string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Store) DeleteExpiredSessions() error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at < strftime('%s', 'now')`)
	if err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}
