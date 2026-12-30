package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"btw-memo/backend/internal/auth"
	"btw-memo/backend/internal/handler/apigen"
)

const healthPingTimeout = 5 * time.Second

// Pinger checks backend dependency readiness (satisfied by *pgxpool.Pool).
type Pinger interface {
	Ping(ctx context.Context) error
}

// MuxConfig configures dependencies for the HTTP router.
type MuxConfig struct {
	Pinger         Pinger
	PageStore      PageStoreFactory
	AuthMiddleware auth.Middleware
}

// NewMux constructs the application's HTTP request multiplexer.
func NewMux(cfg MuxConfig) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", newHealthHandler(cfg.Pinger))

	if cfg.PageStore != nil {
		registerPageRoutes(mux, cfg.PageStore, cfg.AuthMiddleware)
	}

	return mux
}

func newHealthHandler(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")

		if db == nil {
			slog.ErrorContext(r.Context(), "health check failed: database pinger is nil")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(apigen.HealthResponse{OK: false})
			return
		}

		pingCtx, cancel := context.WithTimeout(r.Context(), healthPingTimeout)
		defer cancel()

		if err := db.Ping(pingCtx); err != nil {
			slog.ErrorContext(r.Context(), "health check database ping failed", "err", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(apigen.HealthResponse{OK: false})
			return
		}

		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(apigen.HealthResponse{OK: true})
	}
}
