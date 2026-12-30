package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"btw-memo/backend/internal/handler"
)

type stubPinger struct {
	err error
}

func (s stubPinger) Ping(context.Context) error {
	return s.err
}

func TestHealth(t *testing.T) {
	mux := handler.NewMux(handler.MuxConfig{Pinger: stubPinger{}})

	t.Run("GET /api/health returns ok when DB is reachable", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}

		if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Fatalf("Content-Type = %q, want %q", got, "application/json; charset=utf-8")
		}

		var body struct {
			OK bool `json:"ok"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode body: %v", err)
		}
		if !body.OK {
			t.Fatalf("body.OK = %v, want true", body.OK)
		}
	})

	t.Run("GET /api/health returns 503 when DB ping fails", func(t *testing.T) {
		failingMux := handler.NewMux(handler.MuxConfig{Pinger: stubPinger{err: errors.New("connection refused")}})
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()

		failingMux.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}

		if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Fatalf("Content-Type = %q, want %q", got, "application/json; charset=utf-8")
		}

		var body struct {
			OK bool `json:"ok"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
			t.Fatalf("failed to decode body: %v", err)
		}
		if body.OK {
			t.Fatalf("body.OK = %v, want false", body.OK)
		}
	})

	t.Run("GET /api/health returns 503 when DB pinger is nil", func(t *testing.T) {
		nilMux := handler.NewMux(handler.MuxConfig{})
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/health", nil)
		rec := httptest.NewRecorder()

		nilMux.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
	})

	t.Run("POST /api/health returns 405", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/health", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
		}
	})

	t.Run("unknown path returns 404", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/unknown", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}
