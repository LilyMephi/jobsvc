package bootstrap

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/example/jarvis/internal/adapter/postgres"
	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/config"
	"github.com/example/jarvis/internal/transport/httpapi"
	"github.com/example/jarvis/internal/worker"
)

// ServerOptions maps the application config to HTTP server options.
func ServerOptions(cfg config.Config) httpapi.ServerOptions {
	return httpapi.ServerOptions{
		Addr:              cfg.HTTPAddr,
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
		MaxHeaderBytes:    cfg.HTTPMaxHeaderBytes,
	}
}

func NewRepository(cfg config.Config) (*postgres.Repository, error) {
	repo, err := postgres.NewRepository(cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: repository: %w", err)
	}
	return repo, nil
}

func NewWorkerManager(cfg config.Config, repo *postgres.Repository) (*worker.WorkerManager, error) {
	if repo == nil {
		return nil, errors.New("bootstrap: repository is nil")
	}

	progressStore := postgres.NewJobProgressStore(repo)
	opts := []worker.Options{worker.WithJobProgress(progressStore)}
	if cfg.WorkerQueueSize > 0 {
		opts = append(opts, worker.WithQueueSize(cfg.WorkerQueueSize))
	}
	manager := worker.NewWorkerManager(cfg.WorkerConcurrency, opts...)
	if manager == nil {
		return nil, errors.New("bootstrap: worker manager is nil")
	}

	return manager, nil
}

func NewHandler(repo *postgres.Repository, workers *worker.WorkerManager) *httpapi.Handler {
	service := app.NewJobService(repo, workers)
	return httpapi.NewHandler(service)
}

func NewServer(cfg config.Config, handler *httpapi.Handler) *http.Server {
	return httpapi.CreateServer(handler.Routes(), ServerOptions(cfg))
}
