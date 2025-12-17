package database

import (
	"bot/models"
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/jackc/pgx/v4/stdlib" // PGX Driver
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgres(dsn string) (*PostgresStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		return nil, err
	}
	return &PostgresStore{db: db}, nil
}

func (s *PostgresStore) Close() error {
	return s.db.Close()
}

func (s *PostgresStore) SaveUser(u *models.User) error {
	query := `
		INSERT INTO users (user_id, username, first_name, last_seen_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (user_id) DO UPDATE 
		SET username = EXCLUDED.username, first_name = EXCLUDED.first_name, last_seen_at = NOW();`
	_, err := s.db.Exec(query, u.ID, u.Username, u.FirstName)
	return err
}

func (s *PostgresStore) SaveFile(f *models.File) (bool, error) {
	query := `
		INSERT INTO files (telegram_file_id, telegram_unique_id, file_hash, file_name, file_size, mime_type, category, extension, sender_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NOW())
		ON CONFLICT (telegram_unique_id) DO NOTHING
		RETURNING id;`
	
	var id int
	err := s.db.QueryRow(query, f.TelegramFileID, f.TelegramUniqueID, f.Hash, f.Name, f.Size, f.MimeType, f.Category, f.Extension, f.SenderID).Scan(&id)
	
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	f.ID = id
	return true, nil
}

func (s *PostgresStore) GetExtensions(category string) ([]string, error) {
	query := `SELECT DISTINCT extension FROM files WHERE category = $1 ORDER BY extension`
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

func (s *PostgresStore) GetLetterBuckets(category, extension string) ([]models.LetterBucket, error) {
	query := `
		SELECT UPPER(LEFT(file_name, 1)) as letter, COUNT(*) as count
		FROM files 
		WHERE category = $1 AND extension = $2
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

func (s *PostgresStore) GetFilesByBucket(category, ext, letter string, limit, offset int) ([]models.File, int, error) {
	where := `WHERE category = $1 AND extension = $2 AND UPPER(LEFT(file_name, 1)) = $3`
	
	var total int
	countQuery := fmt.Sprintf(`SELECT COUNT(*) FROM files %s`, where)
	err := s.db.QueryRow(countQuery, category, ext, letter).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := fmt.Sprintf(`
		SELECT id, telegram_file_id, file_name, file_size 
		FROM files %s 
		ORDER BY file_name ASC 
		LIMIT $4 OFFSET $5`, where)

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

func (s *PostgresStore) SearchFiles(params models.SearchParams, limit, offset int) ([]models.File, int, error) {
	baseQuery := `FROM files WHERE 1=1`
	args := []interface{}{}
	argId := 1

	if params.NameQuery != "" {
		if params.ExactMatch {
			baseQuery += fmt.Sprintf(` AND file_name = $%d`, argId)
			args = append(args, params.NameQuery)
		} else {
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

	var total int
	err := s.db.QueryRow(`SELECT COUNT(*) `+baseQuery, args...).Scan(&total)
	if err != nil {
		log.Printf("Search Count Error: %v", err)
		return nil, 0, err
	}

	fetchQuery := `SELECT id, telegram_file_id, file_name, file_size, category, extension, created_at ` + 
				  baseQuery + fmt.Sprintf(` ORDER BY created_at DESC LIMIT $%d OFFSET $%d`, argId, argId+1)
	args = append(args, limit, offset)

	rows, err := s.db.Query(fetchQuery, args...)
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

func (s *PostgresStore) GetFileByID(id int) (*models.File, error) {
	var f models.File
	query := `SELECT telegram_file_id, file_name, mime_type, category FROM files WHERE id = $1`
	err := s.db.QueryRow(query, id).Scan(&f.TelegramFileID, &f.Name, &f.MimeType, &f.Category)
	if err != nil {
		return nil, err
	}
	return &f, nil
}
