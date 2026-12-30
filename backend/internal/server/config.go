package server

import (
	"errors"
	"strings"
	"time"
)

const (
	defaultPort              = "8080"
	defaultDBStartupTimeout  = 10 * time.Second
	defaultShutdownTimeout   = 5 * time.Second
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 10 * time.Second
	defaultWriteTimeout      = 10 * time.Second
	defaultIdleTimeout       = 60 * time.Second
)

// Config holds runtime configuration for the HTTP API server.
type Config struct {
	DatabaseURL       string
	Port              string
	DBStartupTimeout  time.Duration
	ShutdownTimeout   time.Duration
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
}

// LoadConfig reads server configuration using getenv and applies safe defaults.
func LoadConfig(getenv func(string) string) (Config, error) {
	databaseURL := strings.TrimSpace(getenv("DATABASE_URL"))
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL environment variable is required")
	}

	port := strings.TrimSpace(getenv("PORT"))
	if port == "" {
		port = defaultPort
	}

	return Config{
		DatabaseURL:       databaseURL,
		Port:              port,
		DBStartupTimeout:  defaultDBStartupTimeout,
		ShutdownTimeout:   defaultShutdownTimeout,
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		ReadTimeout:       defaultReadTimeout,
		WriteTimeout:      defaultWriteTimeout,
		IdleTimeout:       defaultIdleTimeout,
	}, nil
}

// Addr returns the TCP listen address for the HTTP server.
func (c Config) Addr() string {
	return ":" + c.Port
}
