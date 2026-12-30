package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"btw-memo/backend/internal/db"
)

const migrateTimeout = 5 * time.Minute

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger, os.Args[1:]); err != nil {
		logger.Error("migrate failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, args []string) error {
	cmd := "up"
	if len(args) > 1 {
		return fmt.Errorf("usage: migrate [up|down|status] (got %d args)", len(args))
	}
	if len(args) == 1 {
		cmd = args[0]
	}

	dsn, err := db.ResolveMigrationDSN(os.Getenv("DIRECT_DATABASE_URL"), os.Getenv("DATABASE_URL"))
	if err != nil {
		return fmt.Errorf("DIRECT_DATABASE_URL or DATABASE_URL is required: %w", err)
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(sigCtx, migrateTimeout)
	defer cancel()

	pool, err := db.Open(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	switch cmd {
	case "up":
		results, err := db.MigrateUp(ctx, pool)
		if err != nil {
			return err
		}
		if len(results) == 0 {
			logger.Info("migrations up to date")
			return nil
		}
		for _, r := range results {
			logger.Info("applied migration",
				"version", r.Source.Version,
				"path", r.Source.Path,
				"duration", r.Duration.String(),
			)
		}
		return nil

	case "down":
		result, err := db.MigrateDown(ctx, pool)
		if err != nil {
			return err
		}
		if result == nil || result.Source == nil {
			logger.Info("no migration to roll back")
			return nil
		}
		logger.Info("rolled back migration",
			"version", result.Source.Version,
			"path", result.Source.Path,
			"duration", result.Duration.String(),
		)
		return nil

	case "status":
		statuses, err := db.MigrationStatus(ctx, pool)
		if err != nil {
			return err
		}
		for _, st := range statuses {
			logger.Info("migration status",
				"version", st.Source.Version,
				"path", st.Source.Path,
				"state", st.State,
				"applied_at", st.AppliedAt,
			)
		}
		return nil

	default:
		return fmt.Errorf("unknown command %q (supported: up, down, status)", cmd)
	}
}
