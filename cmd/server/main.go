package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/example/jarvis/internal/adapter/postgres"
	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/config"
	"github.com/example/jarvis/internal/transport/httpapi"
	"github.com/example/jarvis/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	repo, err := postgres.NewRepository(cfg.DatabaseURL, cfg.DBMaxConns)
	if err != nil {
		log.Fatalf("init repository: %v", err)
	}
	defer repo.Close()

	workers := worker.NewWorkerManager(cfg.WorkerConcurrency)
	service := app.NewJobService(repo, workers, nil)
	handler := httpapi.NewHandler(service)
	srv := httpapi.CreateServer(handler, httpapi.ServerOptionsFromConfig(cfg))

	errCh := make(chan error)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("API server listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
			case errCh <- err:
			}
		}
	}()

	select {
	case <-ctx.Done():
		errCh <- ctx.Err()
	case err = <-errCh:
		log.Fatalf("Error while running server: %v", err)
	}
	<-ctx.Done()
	stop()
	log.Println("shutting down...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown: %v", err)
	}
	if err := workers.Shutdown(); err != nil {
		log.Printf("worker shutdown: %v", err)
	}

	log.Println("stopped")
}
