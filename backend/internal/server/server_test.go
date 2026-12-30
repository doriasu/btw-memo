package server_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"btw-memo/backend/internal/server"
)

func mapEnv(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestLoadConfig(t *testing.T) {
	t.Run("rejects missing or blank DATABASE_URL", func(t *testing.T) {
		for _, env := range []map[string]string{
			{},
			{"DATABASE_URL": "   \t\n"},
		} {
			if _, err := server.LoadConfig(mapEnv(env)); err == nil {
				t.Fatalf("LoadConfig(%v) expected error, got nil", env)
			}
		}
	})

	t.Run("applies defaults when PORT is omitted", func(t *testing.T) {
		cfg, err := server.LoadConfig(mapEnv(map[string]string{
			"DATABASE_URL": "  postgres://btw:btw@localhost:5432/btw_memo?sslmode=disable  ",
		}))
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if cfg.DatabaseURL != "postgres://btw:btw@localhost:5432/btw_memo?sslmode=disable" {
			t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
		}
		if cfg.Port != "8080" || cfg.Addr() != ":8080" {
			t.Fatalf("Port/Addr = %q / %q, want 8080 / :8080", cfg.Port, cfg.Addr())
		}
		if cfg.DBStartupTimeout <= 0 || cfg.ShutdownTimeout <= 0 || cfg.ReadHeaderTimeout <= 0 {
			t.Fatalf("expected positive default timeouts, got %+v", cfg)
		}
	})

	t.Run("respects custom PORT", func(t *testing.T) {
		cfg, err := server.LoadConfig(mapEnv(map[string]string{
			"DATABASE_URL": "postgres://localhost/db",
			"PORT":         " 9090 ",
		}))
		if err != nil {
			t.Fatalf("LoadConfig failed: %v", err)
		}
		if cfg.Addr() != ":9090" {
			t.Fatalf("Addr() = %q, want :9090", cfg.Addr())
		}
	})
}

func TestServeListener_GracefulShutdown(t *testing.T) {
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}

	cfg := server.Config{
		Port:              "0",
		ReadHeaderTimeout: time.Second,
		ReadTimeout:       2 * time.Second,
		WriteTimeout:      2 * time.Second,
		IdleTimeout:       5 * time.Second,
		ShutdownTimeout:   2 * time.Second,
	}
	srv := server.NewHTTPServer(cfg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	}))

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- server.ServeListener(ctx, srv, ln, discardLogger(), cfg.ShutdownTimeout)
	}()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+"/ping", nil)
	if err != nil {
		t.Fatalf("new request failed: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /ping failed: %v", err)
	}
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("ServeListener returned error on graceful shutdown: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("ServeListener did not stop after context cancellation")
	}
}

func TestServe_InvalidAddr(t *testing.T) {
	srv := &http.Server{
		Addr:              ":not-a-valid-port",
		ReadHeaderTimeout: time.Second,
	}
	if err := server.Serve(t.Context(), srv, discardLogger(), time.Second); err == nil {
		t.Fatal("Serve with invalid address expected error, got nil")
	}
}
