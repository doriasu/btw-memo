package auth_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"btw-memo/backend/internal/auth"
)

func TestUserIDContext(t *testing.T) {
	t.Run("missing user ID returns false", func(t *testing.T) {
		if id, ok := auth.UserIDFromContext(context.Background()); ok || id != uuid.Nil {
			t.Fatalf("UserIDFromContext(empty) = (%v, %v), want (Nil, false)", id, ok)
		}
	})

	t.Run("nil UUID returns false", func(t *testing.T) {
		ctx := auth.WithUserID(context.Background(), uuid.Nil)
		if id, ok := auth.UserIDFromContext(ctx); ok || id != uuid.Nil {
			t.Fatalf("UserIDFromContext(nil UUID) = (%v, %v), want (Nil, false)", id, ok)
		}
	})

	t.Run("valid user ID round-trips", func(t *testing.T) {
		want := auth.DummyUserID
		ctx := auth.WithUserID(context.Background(), want)
		got, ok := auth.UserIDFromContext(ctx)
		if !ok || got != want {
			t.Fatalf("UserIDFromContext = (%v, %v), want (%v, true)", got, ok, want)
		}
	})
}

func TestNewDummyMiddleware(t *testing.T) {
	var gotID uuid.UUID
	var gotOK bool

	mw := auth.NewDummyMiddleware()
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotID, gotOK = auth.UserIDFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/pages", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !gotOK || gotID != auth.DummyUserID {
		t.Fatalf("middleware injected (%v, %v), want (%v, true)", gotID, gotOK, auth.DummyUserID)
	}
}
