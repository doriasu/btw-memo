package db_test

import (
	"errors"
	"os"
	"testing"

	"btw-memo/backend/internal/db"
)

func TestOpen_EmptyURL(t *testing.T) {
	for _, input := range []string{"", "   ", "\t\n"} {
		pool, err := db.Open(t.Context(), input)
		if pool != nil {
			pool.Close()
			t.Fatalf("Open(%q) returned non-nil pool", input)
		}
		if !errors.Is(err, db.ErrEmptyDatabaseURL) {
			t.Fatalf("Open(%q) err = %v, want %v", input, err, db.ErrEmptyDatabaseURL)
		}
	}
}

func TestOpen_InvalidURL(t *testing.T) {
	pool, err := db.Open(t.Context(), "://not-a-valid-dsn")
	if pool != nil {
		pool.Close()
		t.Fatal("Open with invalid URL returned non-nil pool")
	}
	if err == nil {
		t.Fatal("Open with invalid URL returned nil error")
	}
	if errors.Is(err, db.ErrEmptyDatabaseURL) {
		t.Fatalf("unexpected ErrEmptyDatabaseURL for invalid URL: %v", err)
	}
}

func TestOpen_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL integration test")
	}

	pool, err := db.Open(t.Context(), dsn)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer pool.Close()

	var one int
	if err := pool.QueryRow(t.Context(), "SELECT 1").Scan(&one); err != nil {
		t.Fatalf("SELECT 1 failed: %v", err)
	}
	if one != 1 {
		t.Fatalf("SELECT 1 = %d, want 1", one)
	}
}
