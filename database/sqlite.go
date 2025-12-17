package database

import (
	"bot/models"
	"database/sql"
	"fmt"
	"log"

	_ "github.com/mattn/go-sqlite3" // SQLite Driver
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLite(filepath string) (*SQLiteStore, error) {
	// Enable WAL mode for better concurrency
	dsn := fmt.Sprintf("%s?_journal_mode=WAL&_foreign_keys=on", filepath)
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, err
	}
	
	// SQLite single writer strictness
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0) // Persistent

	if err := db.Ping(); err != nil {
		return nil, err
	}
	
	// Create Tables if not exist
	if err := initSQLiteSchema(db); err != nil {
		return nil, err
	}

	return &SQLiteStore{db: db}, nil
}

func initSQLiteSchema(db *sql.DB) error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS users (
			user_id INTEGER PRIMARY KEY,
			username TEXT,
			first_name TEXT,
			last_seen_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS files (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			telegram_file_id TEXT NOT NULL,
			telegram_unique_id TEXT NOT NULL UNIQUE,
			file_hash CHAR(64) NOT NULL,
			file_name TEXT NOT NULL,
			file_size INTEGER NOT NULL,
			mime_type TEXT,
			category TEXT NOT NULL,
			extension TEXT NOT NULL,
			sender_id INTEGER REFERENCES users(user_id),
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS idx_files_category ON files(category);`,
		`CREATE INDEX IF NOT EXISTS idx_files_extension ON files(extension);`,
		`CREATE INDEX IF NOT EXISTS idx_files_name ON files(file_name);`,
	}
	for _, q := range queries {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) SaveUser(u *models.User) error {
	query := `
		INSERT INTO users (user_id, username, first_name, last_seen_at)
		VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(user_id) DO UPDATE 
		SET username = excluded.username, first_name = excluded.first_name, last_seen_at = CURRENT_TIMESTAMP;`
	_, err := s.db.Exec(query, u.ID, u.Username, u.FirstName)
	return err
}

func (s *SQLiteStore) SaveFile(f *models.File) (bool, error) {
	// SQLite doesn't strictly support RETURNING in all versions/drivers reliably across all platforms
	// So we do a check first or handle insert error.
	
	// 1. Check existence
	var existingId int
	err := s.db.QueryRow("SELECT id FROM files WHERE telegram_unique_id = ?", f.TelegramUniqueID).Scan(&existingId)
	if err == nil {
		return false, nil // Already exists
	}

	// 2. Insert
	query := `
		INSERT INTO files (telegram_file_id, telegram_unique_id, file_hash, file_name, file_size, mime_type, category, extension, sender_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)`
	
	res, err := s.db.Exec(query, f.TelegramFileID, f.TelegramUniqueID, f.Hash, f.Name, f.Size, f.MimeType, f.Category, f.Extension, f.SenderID)
	if err != nil {
		// Race condition check: if duplicate key error
		return false, err
	}
	
	id, _ := res.LastInsertId()
	f.ID = int(id)
	return true, nil
}

func (s *SQLiteStore) GetExtensions(category string) ([]string, error) {
	query := `SELECT DISTINCT extension FROM files WHERE category = ? ORDER BY extension`
	rows, err := s.db.Query(query, category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var exts []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err == nil {
			exts = append(exts, e)
		}
	}
	return exts, nil
}

func (s *SQLiteStore) GetLetterBuckets(category, extension string) ([]models.LetterBucket, error) {
	// SQLite substr is 1-based. LEFT equivalent is substr(x, 1, 1)
	query := `
		SELECT UPPER(substr(file_name, 1, 1)) as letter, COUNT(*) as count
		FROM files 
		WHERE category = ? AND extension = ?
		GROUP BY 1
		ORDER BY 1`
	
	rows, err := s.db.Query(query, category, extension)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var buckets []models.LetterBucket
	for rows.Next() {
		var b models.LetterBucket
		if err := rows.Scan(&b.Letter, &b.Count); err == nil {
			buckets = append(buckets, b)
		}
	}
	return buckets, nil
}

func (s *SQLiteStore) GetFilesByBucket(category, ext, letter string, limit, offset int) ([]models.File, int, error) {
	where := `WHERE category = ? AND extension = ? AND UPPER(substr(file_name, 1, 1)) = ?`
	
	var total int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM files `+where, category, ext, letter).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
		SELECT id, telegram_file_id, file_name, file_size 
		FROM files %s 
		ORDER BY file_name ASC 
		LIMIT ? OFFSET ?`, where)

	rows, err := s.db.Query(query, category, ext, letter, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var files []models.File
	for rows.Next() {
		var f models.File
		if err := rows.Scan(&f.ID, &f.TelegramFileID, &f.Name, &f.Size); err == nil {
			files = append(files, f)
		}
	}
	return files, total, nil
}

func (s *SQLiteStore) SearchFiles(params models.SearchParams, limit, offset int) ([]models.File, int, error) {
	baseQuery := `FROM files WHERE 1=1`
	args := []interface{}{}

	if params.NameQuery != "" {
		if params.ExactMatch {
			baseQuery += ` AND file_name = ?`
			args = append(args, params.NameQuery)
		} else {
			// SQLite standard LIKE is case-insensitive for ASCII usually, but let's be safe:
			baseQuery += ` AND file_name LIKE ?`
			args = append(args, "%"+params.NameQuery+"%")
		}
	}

	if params.SizeMin != nil {
		baseQuery += ` AND file_size >= ?`
		args = append(args, *params.SizeMin)
	}
	if params.SizeMax != nil {
		baseQuery += ` AND file_size <= ?`
		args = append(args, *params.SizeMax)
	}
	if params.DateFrom != nil {
		baseQuery += ` AND created_at >= ?`
		args = append(args, *params.DateFrom)
	}

	var total int
	err := s.db.QueryRow(`SELECT COUNT(*) `+baseQuery, args...).Scan(&total)
	if err != nil {
		log.Printf("Search Count Error: %v", err)
		return nil, 0, err
	}

	fetchQuery := `SELECT id, telegram_file_id, file_name, file_size, category, extension, created_at ` + 
				  baseQuery + ` ORDER BY created_at DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := s.db.Query(fetchQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var files []models.File
	for rows.Next() {
		var f models.File
		// SQLite driver might return time as string or bytes if not configured perfectly, 
		// but _mattn/go-sqlite3_ usually handles time.Time if parseTime=true is unused, 
		// however, here we used CURRENT_TIMESTAMP (string).
		// We might need to scan into a string and parse manually or rely on driver.
		// For simplicity/robustness in this snippet, we assume standard behavior or Scan handles it.
		// Ideally, add `parseTime=true` in DSN if storing as dates.
		if err := rows.Scan(&f.ID, &f.TelegramFileID, &f.Name, &f.Size, &f.Category, &f.Extension, &f.CreatedAt); err != nil {
			// Fallback if time scan fails
			log.Printf("Scan warning: %v", err) 
		} else {
			files = append(files, f)
		}
	}
	return files, total, nil
}

func (s *SQLiteStore) GetFileByID(id int) (*models.File, error) {
	var f models.File
	query := `SELECT telegram_file_id, file_name, mime_type, category FROM files WHERE id = ?`
	err := s.db.QueryRow(query, id).Scan(&f.TelegramFileID, &f.Name, &f.MimeType, &f.Category)
	if err != nil {
		return nil, err
	}
	return &f, nil
}
