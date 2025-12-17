package services

import (
	"bot/models"
	"sync"
	"time"
)

// SessionStore defines storage for temporary user states (like search queries).
type SessionStore interface {
	Get(key string) (models.SearchParams, bool)
	Set(key string, value models.SearchParams)
	Delete(key string)
}

// MemorySessionStore implements SessionStore with automatic TTL cleanup.
type MemorySessionStore struct {
	data      map[string]sessionItem
	mu        sync.RWMutex
	ttl       time.Duration
	stopClean chan struct{}
}

type sessionItem struct {
	value     models.SearchParams
	expiresAt time.Time
}

// NewMemorySessionStore creates a store and starts the cleanup routine.
func NewMemorySessionStore(ttl time.Duration, cleanupInterval time.Duration) *MemorySessionStore {
	store := &MemorySessionStore{
		data:      make(map[string]sessionItem),
		ttl:       ttl,
		stopClean: make(chan struct{}),
	}
	go store.startCleanup(cleanupInterval)
	return store
}

func (s *MemorySessionStore) Set(key string, value models.SearchParams) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = sessionItem{
		value:     value,
		expiresAt: time.Now().Add(s.ttl),
	}
}

func (s *MemorySessionStore) Get(key string) (models.SearchParams, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, exists := s.data[key]
	if !exists {
		return models.SearchParams{}, false
	}
	if time.Now().After(item.expiresAt) {
		return models.SearchParams{}, false
	}
	return item.value, true
}

func (s *MemorySessionStore) Delete(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
}

func (s *MemorySessionStore) startCleanup(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			s.cleanup()
		case <-s.stopClean:
			return
		}
	}
}

func (s *MemorySessionStore) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for key, item := range s.data {
		if now.After(item.expiresAt) {
			delete(s.data, key)
		}
	}
}

func (s *MemorySessionStore) Stop() {
	close(s.stopClean)
}
