package services

import (
	"testing"
	"time"
	"bot/models"
)

func TestParseSearchQuery(t *testing.T) {
	tests := []struct {
		input    string
		expected float64 // Size Min/Max check
		hasName  bool
		nameVal  string
	}{
		{"size:>10mb", 10 * 1024 * 1024, false, ""},
		{"size:1.5gb", 1.5 * 1024 * 1024 * 1024, false, ""},
		{"name:report.pdf", 0, true, "report.pdf"},
		{"vacation photos", 0, true, "vacation photos"},
		{"size:<100kb name:notes", 100 * 1024, true, "notes"},
	}

	for _, tt := range tests {
		params := ParseSearchQuery(tt.input)

		if tt.input == "size:>10mb" {
			if params.SizeMin == nil || float64(*params.SizeMin) != tt.expected {
				t.Errorf("Expected SizeMin %f, got %v", tt.expected, params.SizeMin)
			}
		}

		if tt.input == "size:1.5gb" {
			if params.SizeMax == nil || float64(*params.SizeMax) != tt.expected {
				t.Errorf("Expected SizeMax %f, got %v", tt.expected, params.SizeMax)
			}
		}

		if tt.hasName {
			if params.NameQuery != tt.nameVal {
				t.Errorf("Expected NameQuery '%s', got '%s'", tt.nameVal, params.NameQuery)
			}
		}
	}
}

func TestMemorySessionStore(t *testing.T) {
	// Very short TTL for testing
	store := NewMemorySessionStore(100*time.Millisecond, 50*time.Millisecond)
	defer store.Stop()

	// Set
	store.Set("key1", models.SearchParams{NameQuery: "test"})

	// Get Immediate
	if _, ok := store.Get("key1"); !ok {
		t.Error("Failed to get key immediately after setting")
	}

	// Wait for expiration
	time.Sleep(200 * time.Millisecond)
	
	// Force cleanup (though routine runs too)
	store.cleanup()

	// Get After Expiration
	if _, ok := store.Get("key1"); ok {
		t.Error("Key should have expired")
	}
}
