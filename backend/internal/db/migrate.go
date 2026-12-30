package db

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"btw-memo/backend/db/migrations"
)

const minMigrationPoolConns = 2

// ResolveMigrationDSN selects DIRECT_DATABASE_URL when set, falling back to DATABASE_URL.
func ResolveMigrationDSN(directURL, databaseURL string) (string, error) {
	if dsn := strings.TrimSpace(directURL); dsn != "" {
		return dsn, nil
	}
	if dsn := strings.TrimSpace(databaseURL); dsn != "" {
		return dsn, nil
	}
	return "", ErrEmptyDatabaseURL
}

// NewMigrationProvider constructs a goose Provider backed by pool with a PostgreSQL session advisory lock.
// Closing the returned Provider closes only the stdlib *sql.DB wrapper and leaves pool open.
func NewMigrationProvider(pool *pgxpool.Pool) (*goose.Provider, error) {
	if pool == nil {
		return nil, errors.New("database pool is required")
	}
	if cfg := pool.Config(); cfg != nil && cfg.MaxConns > 0 && cfg.MaxConns < minMigrationPoolConns {
		return nil, fmt.Errorf("migration pool requires MaxConns >= %d, got %d", minMigrationPoolConns, cfg.MaxConns)
	}

	sqlDB := stdlib.OpenDBFromPool(pool)

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("create goose session locker: %w", err)
	}

	provider, err := goose.NewProvider(
		goose.DialectPostgres,
		sqlDB,
		migrations.FS,
		goose.WithSessionLocker(locker),
	)
	if err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("create goose provider: %w", err)
	}

	return provider, nil
}

// MigrateUp applies all pending embedded SQL migrations to pool.
func MigrateUp(ctx context.Context, pool *pgxpool.Pool) ([]*goose.MigrationResult, error) {
	provider, err := NewMigrationProvider(pool)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = provider.Close()
	}()

	results, err := provider.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("apply migrations up: %w", err)
	}
	return results, nil
}

// MigrateDown rolls back the most recently applied migration on pool.
func MigrateDown(ctx context.Context, pool *pgxpool.Pool) (*goose.MigrationResult, error) {
	provider, err := NewMigrationProvider(pool)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = provider.Close()
	}()

	result, err := provider.Down(ctx)
	if err != nil {
		return nil, fmt.Errorf("apply migration down: %w", err)
	}
	return result, nil
}

// MigrationStatus returns the current status of all embedded SQL migrations on pool.
func MigrationStatus(ctx context.Context, pool *pgxpool.Pool) ([]*goose.MigrationStatus, error) {
	provider, err := NewMigrationProvider(pool)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = provider.Close()
	}()

	statuses, err := provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("get migration status: %w", err)
	}
	return statuses, nil
}
