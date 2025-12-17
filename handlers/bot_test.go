package handlers

import (
	"bot/models"
	"bot/services"
	"bot/ui"
	"testing"
	"time"

	"gopkg.in/telebot.v3"
)

// MockStorage satisfies database.Storage interface
type MockStorage struct{}

func (m *MockStorage) SaveUser(u *models.User) error { return nil }
func (m *MockStorage) SaveFile(f *models.File) (bool, error) { return true, nil }
func (m *MockStorage) GetFileByID(id int) (*models.File, error) { return &models.File{Name: "Test"}, nil }
func (m *MockStorage) GetExtensions(cat string) ([]string, error) { return []string{"jpg"}, nil }
func (m *MockStorage) GetLetterBuckets(cat, ext string) ([]models.LetterBucket, error) { return nil, nil }
func (m *MockStorage) GetFilesByBucket(c, e, l string, lim, off int) ([]models.File, int, error) { return nil, 0, nil }
func (m *MockStorage) SearchFiles(p models.SearchParams, l, o int) ([]models.File, int, error) { return nil, 0, nil }
func (m *MockStorage) Close() error { return nil }

func TestBotHandler_SearchFlow(t *testing.T) {
	// 1. Setup
	// Create a bot instance (offline mode)
	b, _ := telebot.NewBot(telebot.Settings{Offline: true})
	
	store := &MockStorage{}
	session := services.NewMemorySessionStore(1*time.Minute, 1*time.Minute)
	menu := ui.NewMenuBuilder(b)
	
	h := NewBotHandler(b, store, session, menu)

	// 2. Simulate User Input for Search
	// We'll manually inject a session key to test retrieval
	uuid := "test-uuid"
	session.Set(uuid, models.SearchParams{NameQuery: "test"})

	// 3. Verify Session Persistence
	retrieved, exists := session.Get(uuid)
	if !exists {
		t.Fatal("Session should exist")
	}
	if retrieved.NameQuery != "test" {
		t.Errorf("Expected 'test', got '%s'", retrieved.NameQuery)
	}

	// 4. Test Handler Registration (Sanity Check)
	h.Register()
	// Note: Fully testing 'c.Send' requires a mocked telebot Context 
	// which is complex, but this verifies the struct assembly and dependencies.
}
