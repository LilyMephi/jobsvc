package config

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	defaultHTTPAddr              = ":8080"
	defaultHTTPReadHeaderTimeout = 5 * time.Second
	defaultHTTPReadTimeout       = 10 * time.Second
	defaultHTTPWriteTimeout      = 15 * time.Second
	defaultHTTPIdleTimeout       = 60 * time.Second
	defaultHTTPMaxHeaderBytes    = 1 << 20
	defaultDBMaxConns            = 20
	defaultShutdownTimeout       = 10 * time.Second
	defaultLogLevel              = "info"
	allowedLogLevelDebug         = "debug"
	allowedLogLevelInfo          = "info"
	allowedLogLevelWarn          = "warn"
	allowedLogLevelError         = "error"
)

type Config struct {
	HTTPAddr              string
	HTTPReadHeaderTimeout time.Duration
	HTTPReadTimeout       time.Duration
	HTTPWriteTimeout      time.Duration
	HTTPIdleTimeout       time.Duration
	HTTPMaxHeaderBytes    int
	DatabaseURL           string
	DBMaxConns            int32
	ShutdownTimeout       time.Duration
	LogLevel              string
	WorkerConcurrency     int
	WorkerQueueSize       int
}

func Load() (Config, error) {
	if err := loadDotEnv(".env"); err != nil {
		return Config{}, err
	}

	cfg := Config{
		HTTPAddr:              envString("HTTP_ADDR", defaultHTTPAddr),
		HTTPReadHeaderTimeout: defaultHTTPReadHeaderTimeout,
		HTTPReadTimeout:       defaultHTTPReadTimeout,
		HTTPWriteTimeout:      defaultHTTPWriteTimeout,
		HTTPIdleTimeout:       defaultHTTPIdleTimeout,
		HTTPMaxHeaderBytes:    defaultHTTPMaxHeaderBytes,
		DatabaseURL:           strings.TrimSpace(os.Getenv("DATABASE_URL")),
		LogLevel:              strings.ToLower(envString("LOG_LEVEL", defaultLogLevel)),
		DBMaxConns:            defaultDBMaxConns,
		ShutdownTimeout:       defaultShutdownTimeout,
		WorkerConcurrency:     runtime.GOMAXPROCS(0),
	}

	var err error
	if cfg.HTTPReadHeaderTimeout, err = envDuration("HTTP_READ_HEADER_TIMEOUT", defaultHTTPReadHeaderTimeout); err != nil {
		return Config{}, err
	}
	if cfg.HTTPReadTimeout, err = envDuration("HTTP_READ_TIMEOUT", defaultHTTPReadTimeout); err != nil {
		return Config{}, err
	}
	if cfg.HTTPWriteTimeout, err = envDuration("HTTP_WRITE_TIMEOUT", defaultHTTPWriteTimeout); err != nil {
		return Config{}, err
	}
	if cfg.HTTPIdleTimeout, err = envDuration("HTTP_IDLE_TIMEOUT", defaultHTTPIdleTimeout); err != nil {
		return Config{}, err
	}
	if cfg.HTTPMaxHeaderBytes, err = envInt("HTTP_MAX_HEADER_BYTES", defaultHTTPMaxHeaderBytes); err != nil {
		return Config{}, err
	}
	if cfg.DBMaxConns, err = envInt32("DB_MAX_CONNS", defaultDBMaxConns); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = envDuration("SHUTDOWN_TIMEOUT", defaultShutdownTimeout); err != nil {
		return Config{}, err
	}
	if cfg.WorkerConcurrency, err = envInt("WORKER_CONCURRENCY", runtime.GOMAXPROCS(0)); err != nil {
		return Config{}, err
	}
	if cfg.WorkerQueueSize, err = envInt("WORKER_QUEUE_SIZE", 0); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if c.HTTPReadHeaderTimeout <= 0 {
		return errors.New("config: HTTP_READ_HEADER_TIMEOUT must be greater than 0")
	}
	if c.HTTPReadTimeout <= 0 {
		return errors.New("config: HTTP_READ_TIMEOUT must be greater than 0")
	}
	if c.HTTPWriteTimeout <= 0 {
		return errors.New("config: HTTP_WRITE_TIMEOUT must be greater than 0")
	}
	if c.HTTPIdleTimeout <= 0 {
		return errors.New("config: HTTP_IDLE_TIMEOUT must be greater than 0")
	}
	if c.HTTPMaxHeaderBytes <= 0 {
		return errors.New("config: HTTP_MAX_HEADER_BYTES must be greater than 0")
	}
	if c.DatabaseURL == "" {
		return errors.New("config: DATABASE_URL is required")
	}
	if c.DBMaxConns <= 0 {
		return errors.New("config: DB_MAX_CONNS must be greater than 0")
	}
	if c.ShutdownTimeout <= 0 {
		return errors.New("config: SHUTDOWN_TIMEOUT must be greater than 0")
	}
	if c.WorkerConcurrency < 1 {
		return errors.New("config: WORKER_CONCURRENCY must be at least 1")
	}
	if c.WorkerQueueSize < 0 {
		return errors.New("config: WORKER_QUEUE_SIZE must be non-negative")
	}

	switch c.LogLevel {
	case allowedLogLevelDebug, allowedLogLevelInfo, allowedLogLevelWarn, allowedLogLevelError:
	default:
		return fmt.Errorf("config: unsupported LOG_LEVEL %q", c.LogLevel)
	}

	return nil
}

func envString(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return def
}

func envInt(key string, def int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}

	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("config: %s must be an integer: %w", key, err)
	}
	return n, nil
}

func envInt32(key string, def int32) (int32, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}

	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("config: %s must be an integer: %w", key, err)
	}
	return int32(n), nil
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}

	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("config: %s must be a duration (e.g. 10s): %w", key, err)
	}
	return d, nil
}
