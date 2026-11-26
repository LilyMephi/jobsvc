package bootstrap

import (
	"fmt"
	"net/http"

	"github.com/example/jarvis/internal/adapter/postgres"
	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/config"
	"github.com/example/jarvis/internal/transport/httpapi"
	"github.com/example/jarvis/internal/worker"
)

// ServerOptions переводит config.Config в httpapi.ServerOptions.
// Значения по умолчанию и валидация — ответственность config.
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

func NewWorkerManager(cfg config.Config, store worker.JobStore) *worker.WorkerManager {
	return worker.NewWorkerManager(cfg.WorkerConcurrency, worker.WithJobStore(store))
}

func NewHandler(repo *postgres.Repository, workers *worker.WorkerManager) *httpapi.Handler {
	service := app.NewJobService(repo, workers, nil)
	return httpapi.NewHandler(service)
}

func NewServer(cfg config.Config, handler *httpapi.Handler) *http.Server {
	return httpapi.CreateServer(handler.Routes(), ServerOptions(cfg))
}
