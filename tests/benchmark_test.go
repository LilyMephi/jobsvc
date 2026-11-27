package tests

import (
	"context"
	"os"
	"testing"

	"github.com/example/jarvis/internal/adapter/postgres"
	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
)

func BenchmarkJobTransition(b *testing.B) {
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		job, err := domain.NewJob("m", []byte(`{}`), 0)
		if err != nil {
			b.Fatal(err)
		}
		if !job.TransitionTo(domain.StatusQueued) {
			b.Fatal("pending->queued rejected")
		}
		if !job.TransitionTo(domain.StatusRunning) {
			b.Fatal("queued->running rejected")
		}
		if !job.TransitionTo(domain.StatusSucceeded) {
			b.Fatal("running->succeeded rejected")
		}
	}
}

func BenchmarkCreateJobService(b *testing.B) {
	repo := &mockRepo{}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := svc.CreateJob(context.Background(), "m", []byte(`{}`), 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPostgresCreateJob(b *testing.B) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		b.Skip("TEST_DATABASE_URL is not set")
	}

	repo, err := postgres.NewRepository(dsn, 4)
	if err != nil {
		b.Fatal(err)
	}
	defer repo.Close()

	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		job, err := domain.NewJob("bench", []byte(`{"i":1}`), 0)
		if err != nil {
			b.Fatal(err)
		}
		job.Status = domain.StatusQueued
		if err := repo.Create(context.Background(), job); err != nil {
			b.Fatal(err)
		}
	}
}
