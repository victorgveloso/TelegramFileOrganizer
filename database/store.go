package database

import (
	"bot/models"
	"io"
)

// Storage defines the interface for database operations.
// This allows swapping between PostgreSQL, SQLite, or other backends.
type Storage interface {
	// User Operations
	SaveUser(u *models.User) error

	// File Operations
	SaveFile(f *models.File) (bool, error)
	GetFileByID(id int) (*models.File, error)
	
	// Navigation/Browsing
	GetExtensions(category string) ([]string, error)
	GetLetterBuckets(category, extension string) ([]models.LetterBucket, error)
	GetFilesByBucket(category, ext, letter string, limit, offset int) ([]models.File, int, error)
	
	// Search
	SearchFiles(params models.SearchParams, limit, offset int) ([]models.File, int, error)

	// Maintenance
	Close() error
}

// ComputeHash is a helper that doesn't depend on the specific DB implementation
// keeping it here or in a utils package is fine.
func ComputeHash(r io.Reader) (string, error) {
	// Implementation provided in implementations, or we can move the existing shared function here
	// For now, implementations will import the crypto packages they need or we keep the helper distinct.
	return "", nil 
}
