package database

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"time"

	"bot/models"

	_ "github.com/jackc/pgx/v4/stdlib" // PGX Driver
)

type DB struct {
	*sql.DB
}

func New(dsn string) (*DB, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	// Connection pooling configuration
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, err
	}
	return &DB{db}, nil
}

// SaveUser upserts a user
func (db *DB) SaveUser(u *models.User) error {
	query := `
		INSERT INTO users (user_id, username, first_name, last_seen_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (user_id) DO UPDATE 
		SET username = EXCLUDED.username, first_name = EXCLUDED.first_name, last_seen_at = NOW();`
	_, err := db.Exec(query, u.ID, u.Username, u.FirstName)
	return err
}

// SaveFile inserts a file record
// Returns (true, nil) if created, (false, nil) if duplicate, (false, err) on error
func (db *DB) SaveFile(f *models.File) (bool, error) {
	query := `
		INSERT INTO files (telegram_file_id, telegram_unique_id, file_hash, file_name, file_size, mime_type, category, extension, sender_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (telegram_unique_id) DO NOTHING
		RETURNING id;`
	
	var id int
	err := db.QueryRow(query, f.TelegramFileID, f.TelegramUniqueID, f.Hash, f.Name, f.Size, f.MimeType, f.Category, f.Extension, f.SenderID).Scan(&id)
	
	if err == sql.ErrNoRows {
		// No rows returned means conflict (DO NOTHING) triggered
		return false, nil
	}
	if err != nil {
		return false, err
	}
	
	f.ID = id
	return true, nil
}

// ComputeHash calculates SHA256 from a stream
func ComputeHash(r io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, r); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// GetExtensions returns distinct extensions for a category
func (db *DB) GetExtensions(category string) ([]string, error) {
	query := `SELECT DISTINCT extension FROM files WHERE category = $1 ORDER BY extension`
	rows, err := db.Query(query, category)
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

// GetLetterBuckets returns available first letters for a category+extension
func (db *DB) GetLetterBuckets(category, extension string) ([]models.LetterBucket, error) {
	// Group by first character (upper case)
	query := `
		SELECT UPPER(LEFT(file_name, 1)) as letter, COUNT(*) as count
		FROM files 
		WHERE category = $1 AND extension = $2
		GROUP BY 1
		ORDER BY 1`
	
	rows, err := db.Query(query, category, extension)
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

// GetFilesByBucket returns paginated files for a specific letter bucket
func (db *DB) GetFilesByBucket(category, ext, letter string, limit, offset int) ([]models.File, int, error) {
	// Common WHERE clause
	where := `WHERE category = $1 AND extension = $2 AND UPPER(LEFT(file_name, 1)) = $3`
	
	// Get Total Count
	var total int
	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM files %s`, where)
	err := db.QueryRow(countQuery, category, ext, letter).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	// Get Data
	query := fmt.Sprintf(`
		SELECT id, telegram_file_id, file_name, file_size 
		FROM files %s 
		ORDER BY file_name ASC 
		LIMIT $4 OFFSET $5`, where)

	rows, err := db.Query(query, category, ext, letter, limit, offset)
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

// SearchFiles performs the advanced search
func (db *DB) SearchFiles(params models.SearchParams, limit, offset int) ([]models.File, int, error) {
	baseQuery := `FROM files WHERE 1=1`
	args := []interface{}{}
	argId := 1

	if params.NameQuery != "" {
		if params.ExactMatch {
			baseQuery += fmt.Sprintf(` AND file_name = $%d`, argId)
			args = append(args, params.NameQuery)
		} else {
			// Fuzzy match using Trigram or ILIKE
			baseQuery += fmt.Sprintf(` AND file_name ILIKE $%d`, argId)
			args = append(args, "%"+params.NameQuery+"%")
		}
		argId++
	}

	if params.SizeMin != nil {
		baseQuery += fmt.Sprintf(` AND file_size >= $%d`, argId)
		args = append(args, *params.SizeMin)
		argId++
	}

	if params.SizeMax != nil {
		baseQuery += fmt.Sprintf(` AND file_size <= $%d`, argId)
		args = append(args, *params.SizeMax)
		argId++
	}

	if params.DateFrom != nil {
		baseQuery += fmt.Sprintf(` AND created_at >= $%d`, argId)
		args = append(args, *params.DateFrom)
		argId++
	}

	// Count Total
	var total int
	err := db.QueryRow(`SELECT COUNT(*) `+baseQuery, args...).Scan(&total)
	if err != nil {
		log.Printf("Search Count Error: %v", err)
		return nil, 0, err
	}

	// Fetch Rows
	fetchQuery := `SELECT id, telegram_file_id, file_name, file_size, category, extension, created_at ` + 
				  baseQuery + fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, argId, argId+1)
	
	args = append(args, limit, offset)

	rows, err := db.Query(fetchQuery, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var files []models.File
	for rows.Next() {
		var f models.File
		if err := rows.Scan(&f.ID, &f.TelegramFileID, &f.Name, &f.Size, &f.Category, &f.Extension, &f.CreatedAt); err == nil {
			files = append(files, f)
		}
	}

	return files, total, nil
}

func (db *DB) GetFileByID(id int) (*models.File, error) {
	var f models.File
	query := `SELECT telegram_file_id, file_name, mime_type, category FROM files WHERE id = $1`
	err := db.QueryRow(query, id).Scan(&f.TelegramFileID, &f.Name, &f.MimeType, &f.Category)
	if err != nil {
		return nil, err
	}
	return &f, nil
}
