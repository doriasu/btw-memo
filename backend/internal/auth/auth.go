package auth

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"btw-memo/backend/internal/repo"
)

// DummyUserID is the fixed development user ID used in Phase 1-6 before Clerk auth (Phase 7).
// Never seed this ID in SQL migration files.
var DummyUserID = uuid.MustParse("01900000-0000-7000-8000-000000000001")

type contextKey struct{}

// Middleware authenticates an incoming HTTP request and attaches the verified user ID to context.
type Middleware func(http.Handler) http.Handler

// WithUserID stores userID in ctx.
func WithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, contextKey{}, userID)
}

// UserIDFromContext extracts the verified user ID from ctx.
func UserIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	userID, ok := ctx.Value(contextKey{}).(uuid.UUID)
	if !ok || userID == uuid.Nil {
		return uuid.Nil, false
	}
	return userID, true
}

// NewDummyMiddleware returns a Phase 1-6 middleware that always injects DummyUserID.
func NewDummyMiddleware() Middleware {
	return NewFixedUserMiddleware(DummyUserID)
}

// NewFixedUserMiddleware returns a middleware that injects a fixed userID into every request.
func NewFixedUserMiddleware(userID uuid.UUID) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithUserID(r.Context(), userID)))
		})
	}
}

// EnsureDummyUser idempotently seeds DummyUserID in the users table at server startup.
func EnsureDummyUser(ctx context.Context, pool *pgxpool.Pool) error {
	userRepo, err := repo.NewUserRepo(pool, DummyUserID)
	if err != nil {
		return fmt.Errorf("create dummy user repo: %w", err)
	}
	if err := userRepo.EnsureUser(ctx); err != nil {
		return fmt.Errorf("ensure dummy user: %w", err)
	}
	return nil
}
