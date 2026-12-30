package db_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pressly/goose/v3"

	"btw-memo/backend/internal/db"
)

func TestResolveMigrationDSN(t *testing.T) {
	tests := []struct {
		name        string
		directURL   string
		databaseURL string
		want        string
		wantErr     error
	}{
		{
			name:        "prefers DIRECT_DATABASE_URL",
			directURL:   "  postgres://direct/db  ",
			databaseURL: "postgres://pooled/db",
			want:        "postgres://direct/db",
		},
		{
			name:        "falls back to DATABASE_URL",
			directURL:   "   ",
			databaseURL: "postgres://local/db",
			want:        "postgres://local/db",
		},
		{
			name:        "returns ErrEmptyDatabaseURL when both empty",
			directURL:   "",
			databaseURL: "\t\n",
			wantErr:     db.ErrEmptyDatabaseURL,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := db.ResolveMigrationDSN(tt.directURL, tt.databaseURL)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("ResolveMigrationDSN() err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("ResolveMigrationDSN() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestNewMigrationProvider_NilPool(t *testing.T) {
	provider, err := db.NewMigrationProvider(nil)
	if provider != nil {
		_ = provider.Close()
		t.Fatal("NewMigrationProvider(nil) returned non-nil provider")
	}
	if err == nil {
		t.Fatal("NewMigrationProvider(nil) returned nil error")
	}
}

func TestMigrate_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping PostgreSQL migration test")
	}

	ctx := t.Context()
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer pool.Close()

	// Apply up twice to verify idempotency.
	if _, err := db.MigrateUp(ctx, pool); err != nil {
		t.Fatalf("first MigrateUp failed: %v", err)
	}
	second, err := db.MigrateUp(ctx, pool)
	if err != nil {
		t.Fatalf("second MigrateUp failed: %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("second MigrateUp applied %d migrations, want 0", len(second))
	}

	statuses, err := db.MigrationStatus(ctx, pool)
	if err != nil {
		t.Fatalf("MigrationStatus failed: %v", err)
	}
	if len(statuses) == 0 || statuses[0].State != goose.StateApplied {
		t.Fatalf("expected 00001_init.sql to be applied, got %+v", statuses)
	}

	// Verify Down -> Up round-trip cleanly drops and recreates tables.
	if _, err := db.MigrateDown(ctx, pool); err != nil {
		t.Fatalf("MigrateDown failed: %v", err)
	}
	reapplied, err := db.MigrateUp(ctx, pool)
	if err != nil {
		t.Fatalf("re-MigrateUp after Down failed: %v", err)
	}
	if len(reapplied) != 1 {
		t.Fatalf("re-MigrateUp applied %d migrations, want 1", len(reapplied))
	}

	const (
		userA  = "01900000-0000-7000-8000-000000000101"
		userB  = "01900000-0000-7000-8000-000000000102"
		pageA  = "01900000-0000-7000-8000-000000000201"
		block0 = "01900000-0000-7000-8000-000000000301"
		block1 = "01900000-0000-7000-8000-000000000302"
		blockX = "01900000-0000-7000-8000-000000000399"
	)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, "DELETE FROM users WHERE id IN ($1, $2)", userA, userB)
	})

	if _, err := pool.Exec(ctx, "INSERT INTO users (id) VALUES ($1), ($2)", userA, userB); err != nil {
		t.Fatalf("insert users failed: %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO pages (id, user_id) VALUES ($1, $2)", pageA, userA); err != nil {
		t.Fatalf("insert page failed: %v", err)
	}
	if _, err := pool.Exec(
		ctx,
		"INSERT INTO blocks (id, user_id, page_id, position, text) VALUES ($1, $2, $3, 0, 'first'), ($4, $2, $3, 1, 'second')",
		block0, userA, pageA, block1,
	); err != nil {
		t.Fatalf("insert blocks failed: %v", err)
	}

	// 1. Negative position must fail check constraint (23514).
	_, err = pool.Exec(
		ctx,
		"INSERT INTO blocks (id, user_id, page_id, position, text) VALUES ($1, $2, $3, -1, 'neg')",
		blockX, userA, pageA,
	)
	assertPGCode(t, err, "23514", "negative block position")

	// 2. Cross-user reference to another user's page must fail composite FK (23503).
	_, err = pool.Exec(
		ctx,
		"INSERT INTO blocks (id, user_id, page_id, position, text) VALUES ($1, $2, $3, 2, 'cross-user')",
		blockX, userB, pageA,
	)
	assertPGCode(t, err, "23503", "cross-user composite FK")

	// 3. Duplicate position fails immediately under INITIALLY IMMEDIATE (23505).
	_, err = pool.Exec(
		ctx,
		"INSERT INTO blocks (id, user_id, page_id, position, text) VALUES ($1, $2, $3, 0, 'dup')",
		blockX, userA, pageA,
	)
	assertPGCode(t, err, "23505", "immediate duplicate position")

	// 4. Swapping positions succeeds inside a Tx with DEFERRED constraint.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin tx failed: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SET CONSTRAINTS uq_blocks_user_page_position DEFERRED"); err != nil {
		t.Fatalf("SET CONSTRAINTS DEFERRED failed: %v", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE blocks SET position = 1 WHERE user_id = $1 AND page_id = $2 AND id = $3", userA, pageA, block0); err != nil {
		t.Fatalf("swap step 1 failed: %v", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE blocks SET position = 0 WHERE user_id = $1 AND page_id = $2 AND id = $3", userA, pageA, block1); err != nil {
		t.Fatalf("swap step 2 failed: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit swapped positions failed: %v", err)
	}

	// 5. Deleting user cascades to pages and blocks.
	if _, err := pool.Exec(ctx, "DELETE FROM users WHERE id = $1", userA); err != nil {
		t.Fatalf("delete userA failed: %v", err)
	}
	var remainingBlocks int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM blocks WHERE user_id = $1", userA).Scan(&remainingBlocks); err != nil {
		t.Fatalf("count blocks failed: %v", err)
	}
	if remainingBlocks != 0 {
		t.Fatalf("expected 0 remaining blocks after user cascade delete, got %d", remainingBlocks)
	}
}

func assertPGCode(t *testing.T, err error, wantCode, label string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s: expected PG error %s, got nil", label, wantCode)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("%s: expected *pgconn.PgError, got %T: %v", label, err, err)
	}
	if pgErr.Code != wantCode {
		t.Fatalf("%s: PG error code = %s, want %s (%v)", label, pgErr.Code, wantCode, pgErr)
	}
}
