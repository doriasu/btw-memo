package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"btw-memo/backend/internal/auth"
	"btw-memo/backend/internal/db"
	"btw-memo/backend/internal/handler"
)

// Run connects dependencies, wires the HTTP server, and serves until ctx is canceled.
func Run(ctx context.Context, cfg Config, logger *slog.Logger) error {
	pool, err := openDatabase(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

	srv := NewHTTPServer(cfg, BuildHandler(pool))
	return Serve(ctx, srv, logger, cfg.ShutdownTimeout)
}

func openDatabase(ctx context.Context, cfg Config, logger *slog.Logger) (*pgxpool.Pool, error) {
	dbCtx, cancel := context.WithTimeout(ctx, cfg.DBStartupTimeout)
	defer cancel()

	pool, err := db.Open(dbCtx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	logger.Info("connected to PostgreSQL")

	if err := auth.EnsureDummyUser(dbCtx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("seed dummy user: %w", err)
	}

	return pool, nil
}

// BuildHandler wires HTTP routes and authentication middleware for the API server.
func BuildHandler(pool *pgxpool.Pool) http.Handler {
	return handler.NewMux(handler.MuxConfig{
		Pinger:         pool,
		PageStore:      handler.NewPoolPageStoreFactory(pool),
		AuthMiddleware: auth.NewDummyMiddleware(),
	})
}

// NewHTTPServer constructs an http.Server with the timeouts defined in cfg.
func NewHTTPServer(cfg Config, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              cfg.Addr(),
		Handler:           h,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}
}

// Serve binds srv.Addr and delegates to ServeListener.
func Serve(ctx context.Context, srv *http.Server, logger *slog.Logger, shutdownTimeout time.Duration) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", srv.Addr, err)
	}
	return ServeListener(ctx, srv, ln, logger, shutdownTimeout)
}

// ServeListener runs srv on ln and performs graceful shutdown when ctx is canceled.
func ServeListener(
	ctx context.Context,
	srv *http.Server,
	ln net.Listener,
	logger *slog.Logger,
	shutdownTimeout time.Duration,
) error {
	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "addr", ln.Addr().String())
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	case <-ctx.Done():
		logger.Info("shutting down HTTP server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
		logger.Info("server stopped")
		return nil
	}
}
