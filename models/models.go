package models

import (
	"time"
)

type FileType string

const (
	TypeImage      FileType = "image"
	TypeVideo      FileType = "video"
	TypeAudio      FileType = "audio"
	TypeArchive    FileType = "archive"
	TypeExecutable FileType = "executable"
	TypeDocument   FileType = "document"
	TypeOther      FileType = "other"
)

// File represents a tracked file in the database
type File struct {
	ID               int       `json:"id" db:"id"`
	TelegramFileID   string    `json:"telegram_file_id" db:"telegram_file_id"`
	TelegramUniqueID string    `json:"telegram_unique_id" db:"telegram_unique_id"`
	Hash             string    `json:"hash" db:"file_hash"`
	Name             string    `json:"name" db:"file_name"`
	Size             int64     `json:"size" db:"file_size"`
	MimeType         string    `json:"mime_type" db:"mime_type"`
	Category         FileType  `json:"category" db:"category"`
	Extension        string    `json:"extension" db:"extension"`
	SenderID         int64     `json:"sender_id" db:"sender_id"`
	CreatedAt        time.Time `json:"created_at" db:"created_at"`
}

// User represents a Telegram user
type User struct {
	ID        int64     `json:"id" db:"user_id"`
	Username  string    `json:"username" db:"username"`
	FirstName string    `json:"first_name" db:"first_name"`
	LastSeen  time.Time `json:"last_seen" db:"last_seen_at"`
}

// SearchParams defines the parsed search criteria
type SearchParams struct {
	NameQuery   string
	DateFrom    *time.Time
	DateTo      *time.Time
	SizeMin     *int64
	SizeMax     *int64
	ExactMatch  bool
}

// LetterBucket represents the count of files starting with a specific letter
type LetterBucket struct {
	Letter string `db:"letter"`
	Count  int    `db:"count"`
}
