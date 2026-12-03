package tests

import (
	"testing"
	"time"

	"github.com/example/jarvis/internal/bootstrap"
	"github.com/example/jarvis/internal/config"
)

const validDatabaseURL = "postgres://user:pass@localhost:5432/db"

func setCleanEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", validDatabaseURL)
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("HTTP_READ_HEADER_TIMEOUT", "")
	t.Setenv("HTTP_READ_TIMEOUT", "")
	t.Setenv("HTTP_WRITE_TIMEOUT", "")
	t.Setenv("HTTP_IDLE_TIMEOUT", "")
	t.Setenv("HTTP_MAX_HEADER_BYTES", "")
	t.Setenv("DB_MAX_CONNS", "")
	t.Setenv("SHUTDOWN_TIMEOUT", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("WORKER_CONCURRENCY", "")
	t.Setenv("WORKER_QUEUE_SIZE", "")
}

func TestConfigLoadCustom(t *testing.T) {
	t.Setenv("DATABASE_URL", validDatabaseURL)
	t.Setenv("HTTP_ADDR", ":1234")
	t.Setenv("HTTP_READ_HEADER_TIMEOUT", "1s")
	t.Setenv("HTTP_READ_TIMEOUT", "2s")
	t.Setenv("HTTP_WRITE_TIMEOUT", "3s")
	t.Setenv("HTTP_IDLE_TIMEOUT", "4s")
	t.Setenv("HTTP_MAX_HEADER_BYTES", "2048")
	t.Setenv("DB_MAX_CONNS", "5")
	t.Setenv("SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("WORKER_CONCURRENCY", "2")
	t.Setenv("WORKER_QUEUE_SIZE", "16")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.DatabaseURL != validDatabaseURL {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.HTTPAddr != ":1234" {
		t.Fatalf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.HTTPReadHeaderTimeout != time.Second {
		t.Fatalf("HTTPReadHeaderTimeout = %v", cfg.HTTPReadHeaderTimeout)
	}
	if cfg.HTTPReadTimeout != 2*time.Second {
		t.Fatalf("HTTPReadTimeout = %v", cfg.HTTPReadTimeout)
	}
	if cfg.HTTPWriteTimeout != 3*time.Second {
		t.Fatalf("HTTPWriteTimeout = %v", cfg.HTTPWriteTimeout)
	}
	if cfg.HTTPIdleTimeout != 4*time.Second {
		t.Fatalf("HTTPIdleTimeout = %v", cfg.HTTPIdleTimeout)
	}
	if cfg.HTTPMaxHeaderBytes != 2048 {
		t.Fatalf("HTTPMaxHeaderBytes = %d", cfg.HTTPMaxHeaderBytes)
	}
	if cfg.DBMaxConns != 5 {
		t.Fatalf("DBMaxConns = %d", cfg.DBMaxConns)
	}
	if cfg.ShutdownTimeout != 3*time.Second {
		t.Fatalf("ShutdownTimeout = %v", cfg.ShutdownTimeout)
	}
	if cfg.LogLevel != "debug" {
		t.Fatalf("LogLevel = %q", cfg.LogLevel)
	}
	if cfg.WorkerConcurrency != 2 {
		t.Fatalf("WorkerConcurrency = %d", cfg.WorkerConcurrency)
	}
	if cfg.WorkerQueueSize != 16 {
		t.Fatalf("WorkerQueueSize = %d, want 16", cfg.WorkerQueueSize)
	}
}

func TestConfigDefaults(t *testing.T) {
	setCleanEnv(t)

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.HTTPReadHeaderTimeout != 5*time.Second {
		t.Fatalf("HTTPReadHeaderTimeout = %v, want 5s", cfg.HTTPReadHeaderTimeout)
	}
	if cfg.HTTPReadTimeout != 10*time.Second {
		t.Fatalf("HTTPReadTimeout = %v, want 10s", cfg.HTTPReadTimeout)
	}
	if cfg.HTTPWriteTimeout != 15*time.Second {
		t.Fatalf("HTTPWriteTimeout = %v, want 15s", cfg.HTTPWriteTimeout)
	}
	if cfg.HTTPIdleTimeout != 60*time.Second {
		t.Fatalf("HTTPIdleTimeout = %v, want 60s", cfg.HTTPIdleTimeout)
	}
	if cfg.HTTPMaxHeaderBytes != 1<<20 {
		t.Fatalf("HTTPMaxHeaderBytes = %d, want %d", cfg.HTTPMaxHeaderBytes, 1<<20)
	}
	if cfg.DBMaxConns != 20 {
		t.Fatalf("DBMaxConns = %d, want 20", cfg.DBMaxConns)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("ShutdownTimeout = %v, want 10s", cfg.ShutdownTimeout)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel = %q, want info", cfg.LogLevel)
	}
	if cfg.WorkerConcurrency < 1 {
		t.Fatalf("WorkerConcurrency = %d, want >= 1", cfg.WorkerConcurrency)
	}
	if cfg.WorkerQueueSize != 0 {
		t.Fatalf("WorkerQueueSize = %d, want 0 (auto)", cfg.WorkerQueueSize)
	}
}

func TestBootstrapServerOptions(t *testing.T) {
	cfg := config.Config{
		HTTPAddr:              ":9999",
		HTTPReadHeaderTimeout: time.Second,
		HTTPReadTimeout:       2 * time.Second,
		HTTPWriteTimeout:      3 * time.Second,
		HTTPIdleTimeout:       4 * time.Second,
		HTTPMaxHeaderBytes:    2048,
	}

	opts := bootstrap.ServerOptions(cfg)

	if opts.Addr != cfg.HTTPAddr ||
		opts.ReadHeaderTimeout != cfg.HTTPReadHeaderTimeout ||
		opts.ReadTimeout != cfg.HTTPReadTimeout ||
		opts.WriteTimeout != cfg.HTTPWriteTimeout ||
		opts.IdleTimeout != cfg.HTTPIdleTimeout ||
		opts.MaxHeaderBytes != cfg.HTTPMaxHeaderBytes {
		t.Fatalf("options not mapped from config: %+v", opts)
	}
}

func TestConfigErrors(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{name: "missing database url", key: "DATABASE_URL", value: ""},
		{name: "invalid read header timeout", key: "HTTP_READ_HEADER_TIMEOUT", value: "nope"},
		{name: "zero read timeout", key: "HTTP_READ_TIMEOUT", value: "0s"},
		{name: "invalid write timeout", key: "HTTP_WRITE_TIMEOUT", value: "abc"},
		{name: "zero idle timeout", key: "HTTP_IDLE_TIMEOUT", value: "0s"},
		{name: "invalid max header bytes", key: "HTTP_MAX_HEADER_BYTES", value: "abc"},
		{name: "zero max header bytes", key: "HTTP_MAX_HEADER_BYTES", value: "0"},
		{name: "invalid db max conns", key: "DB_MAX_CONNS", value: "abc"},
		{name: "zero db max conns", key: "DB_MAX_CONNS", value: "0"},
		{name: "invalid shutdown timeout", key: "SHUTDOWN_TIMEOUT", value: "nope"},
		{name: "zero shutdown timeout", key: "SHUTDOWN_TIMEOUT", value: "0s"},
		{name: "invalid worker concurrency", key: "WORKER_CONCURRENCY", value: "0"},
		{name: "negative worker queue size", key: "WORKER_QUEUE_SIZE", value: "-1"},
		{name: "invalid log level", key: "LOG_LEVEL", value: "loud"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setCleanEnv(t)
			t.Setenv(tt.key, tt.value)

			if _, err := config.Load(); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
