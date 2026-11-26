package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/example/jarvis/internal/adapter/postgres"
	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/config"
	"github.com/example/jarvis/internal/transport/httpapi"
	"github.com/example/jarvis/internal/worker"
)

func main() {
	if err := run(); err != nil {
		log.Printf("server stopped with error: %v", err)
		os.Exit(1)
	}
	log.Println("server stopped")
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	repo, err := postgres.NewRepository(cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		return fmt.Errorf("init repository: %w", err)
	}
	defer repo.Close()

	workers := worker.NewWorkerManager(cfg.WorkerConcurrency)

	service := app.NewJobService(repo, workers, nil)
	handler := httpapi.NewHandler(service)
	srv := httpapi.CreateServer(handler.Routes(handler), httpapi.ServerOptionsFromConfig(cfg))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("API server listening on %s", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		log.Println("shutdown signal received")
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve: %w", err)
		}
		return nil
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	var errs []error
	if err := srv.Shutdown(shutdownCtx); err != nil {
		errs = append(errs, fmt.Errorf("shutdown http server: %w", err))
	}
	if err := workers.Shutdown(); err != nil {
		errs = append(errs, fmt.Errorf("shutdown workers: %w", err))
	}

	return errors.Join(errs...)
}
