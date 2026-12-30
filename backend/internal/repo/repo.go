package repo

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"btw-memo/backend/internal/db/sqlcgen"
)

// UserRepo scopes all database operations to a single authenticated user ID.
type UserRepo struct {
	pool   *pgxpool.Pool
	userID uuid.UUID
}

// NewUserRepo creates a repository bound to userID.
func NewUserRepo(pool *pgxpool.Pool, userID uuid.UUID) (*UserRepo, error) {
	if pool == nil {
		return nil, errors.New("database pool is required")
	}
	if userID == uuid.Nil {
		return nil, errors.New("user ID is required")
	}
	return &UserRepo{
		pool:   pool,
		userID: userID,
	}, nil
}

// UserID returns the user ID bound to this repository.
func (r *UserRepo) UserID() uuid.UUID {
	return r.userID
}

// EnsureUser idempotently creates the bound user record if it does not exist.
func (r *UserRepo) EnsureUser(ctx context.Context) error {
	return r.withTx(ctx, false, func(_ pgx.Tx, q *sqlcgen.Queries) error {
		if err := q.EnsureUser(ctx, r.userID); err != nil {
			return fmt.Errorf("ensure user: %w", err)
		}
		return nil
	})
}

// withTx executes fn inside a PostgreSQL transaction.
// All read and write repository methods go through this entry point so Phase 8 RLS
// can be enabled in one place via set_config('app.current_user_id', r.userID, true).
func (r *UserRepo) withTx(
	ctx context.Context,
	readOnly bool,
	fn func(tx pgx.Tx, q *sqlcgen.Queries) error,
) error {
	accessMode := pgx.ReadWrite
	if readOnly {
		accessMode = pgx.ReadOnly
	}

	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: accessMode})
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if err := fn(tx, sqlcgen.New(tx)); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// withPageWriteTx locks the parent page row first (FOR NO KEY UPDATE via UPDATE),
// verifies ownership, bumps pages.updated_at, and then runs fn.
// Enforcing parent-first lock order prevents AB-BA deadlocks across page-scoped writes.
func (r *UserRepo) withPageWriteTx(
	ctx context.Context,
	pageID uuid.UUID,
	fn func(tx pgx.Tx, q *sqlcgen.Queries, page sqlcgen.Page) error,
) error {
	return r.withTx(ctx, false, func(tx pgx.Tx, q *sqlcgen.Queries) error {
		page, err := q.TouchPageForWrite(ctx, sqlcgen.TouchPageForWriteParams{
			UserID: r.userID,
			ID:     pageID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock page for write: %w", err)
		}

		return fn(tx, q, page)
	})
}
