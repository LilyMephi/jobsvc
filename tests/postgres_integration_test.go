package tests

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"uuid"

	"github.com/example/jarvis/internal/adapter/postgres"
	"github.com/example/jarvis/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func integrationRepo(t *testing.T) (*postgres.Repository, *pgxpool.Pool) {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("REQUIRE_INTEGRATION") == "1" {
			t.Fatal("TEST_DATABASE_URL is required")
		}
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx := context.Background()

	repo, err := postgres.NewRepository(dsn, 4)
	if err != nil {
		t.Fatalf("NewRepository: %v", err)
	}
	t.Cleanup(repo.Close)

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, "TRUNCATE jobs"); err != nil {
		t.Fatalf("truncate jobs: %v", err)
	}

	return repo, pool
}

func integrationCreateJob(t *testing.T, repo *postgres.Repository) *domain.Job {
	t.Helper()

	job, err := domain.NewJob("test-model", []byte(`{"n":1}`), 5)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := repo.Create(context.Background(), job); err != nil {
		t.Fatalf("Create: %v", err)
	}
	return job
}

func TestPostgresCreateJob(t *testing.T) {
	repo, _ := integrationRepo(t)
	job := integrationCreateJob(t, repo)

	if job.ID == uuid.Nil() {
		t.Fatal("id is nil")
	}
	if job.Status != domain.StatusPending {
		t.Fatalf("status = %q, want pending", job.Status)
	}
	if job.Version != 1 {
		t.Fatalf("version = %d, want 1", job.Version)
	}
	if job.AttemptCount != 0 {
		t.Fatalf("attempt_count = %d, want 0", job.AttemptCount)
	}
	if job.CreatedAt.IsZero() || job.UpdatedAt.IsZero() {
		t.Fatal("created_at/updated_at must be set by DB")
	}
	if job.StartedAt != nil || job.FinishedAt != nil {
		t.Fatal("started_at/finished_at must be nil on creation")
	}

	stored, err := repo.GetByID(context.Background(), job.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if stored.Model != "test-model" || stored.Priority != 5 {
		t.Fatalf("stored job = %+v", stored)
	}
	if len(stored.Payload) == 0 {
		t.Fatal("payload is empty")
	}
}

func TestPostgresLifecycle(t *testing.T) {
	repo, _ := integrationRepo(t)
	ctx := context.Background()
	job := integrationCreateJob(t, repo)

	applied, err := repo.Transition(ctx, job.ID, domain.StatusQueued, nil)
	if err != nil || !applied {
		t.Fatalf("pending->queued: applied=%v err=%v", applied, err)
	}

	if applied, err := repo.Transition(ctx, job.ID, domain.StatusRunning, nil); err != nil || !applied {
		t.Fatalf("queued->running: applied=%v err=%v", applied, err)
	}

	got, err := repo.GetByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.StatusRunning {
		t.Fatalf("status = %q, want running", got.Status)
	}
	if got.StartedAt == nil {
		t.Fatal("started_at is nil")
	}
	if got.AttemptCount != 1 {
		t.Fatalf("attempt_count = %d, want 1", got.AttemptCount)
	}

	if applied, err := repo.Transition(ctx, job.ID, domain.StatusSucceeded, nil); err != nil || !applied {
		t.Fatalf("running->succeeded: applied=%v err=%v", applied, err)
	}

	got, err = repo.GetByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.StatusSucceeded {
		t.Fatalf("status = %q, want succeeded", got.Status)
	}
	if got.FinishedAt == nil {
		t.Fatal("finished_at is nil")
	}
}

func TestPostgresCancelPendingAndQueued(t *testing.T) {
	repo, _ := integrationRepo(t)
	ctx := context.Background()

	pending := integrationCreateJob(t, repo)
	applied, err := repo.Transition(ctx, pending.ID, domain.StatusCancelled, nil)
	if err != nil || !applied {
		t.Fatalf("pending->cancelled: applied=%v err=%v", applied, err)
	}
	got, err := repo.GetByID(ctx, pending.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.StatusCancelled || got.FinishedAt == nil {
		t.Fatalf("cancelled pending job = %+v", got)
	}

	queued := integrationCreateJob(t, repo)
	if applied, err := repo.Transition(ctx, queued.ID, domain.StatusQueued, nil); err != nil || !applied {
		t.Fatalf("pending->queued: applied=%v err=%v", applied, err)
	}
	if applied, err := repo.Transition(ctx, queued.ID, domain.StatusCancelled, nil); err != nil || !applied {
		t.Fatalf("queued->cancelled: applied=%v err=%v", applied, err)
	}
	got, err = repo.GetByID(ctx, queued.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.StatusCancelled {
		t.Fatalf("status = %q, want cancelled", got.Status)
	}
}

func TestPostgresCancelWinsOverFinish(t *testing.T) {
	repo, _ := integrationRepo(t)
	ctx := context.Background()
	job := integrationCreateJob(t, repo)

	if applied, err := repo.Transition(ctx, job.ID, domain.StatusQueued, nil); err != nil || !applied {
		t.Fatalf("pending->queued: applied=%v err=%v", applied, err)
	}
	if applied, err := repo.Transition(ctx, job.ID, domain.StatusRunning, nil); err != nil || !applied {
		t.Fatalf("queued->running: applied=%v err=%v", applied, err)
	}
	if applied, err := repo.Transition(ctx, job.ID, domain.StatusCancelRequested, nil); err != nil || !applied {
		t.Fatalf("running->cancel_requested: applied=%v err=%v", applied, err)
	}
	if applied, err := repo.Transition(ctx, job.ID, domain.StatusSucceeded, nil); err != nil || !applied {
		t.Fatalf("running->succeeded: applied=%v err=%v", applied, err)
	}

	got, err := repo.GetByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.StatusCancelled {
		t.Fatalf("status = %q, want cancelled", got.Status)
	}
}

func TestPostgresRunningRequiresQueued(t *testing.T) {
	repo, _ := integrationRepo(t)
	ctx := context.Background()
	job := integrationCreateJob(t, repo)

	applied, err := repo.Transition(ctx, job.ID, domain.StatusRunning, nil)
	if err != nil {
		t.Fatalf("Transition on pending: %v", err)
	}
	if applied {
		t.Fatal("Transition pending->running must not be applied")
	}

	got, err := repo.GetByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.StatusPending {
		t.Fatalf("status = %q, want pending", got.Status)
	}
}

func TestPostgresConcurrentCancel(t *testing.T) {
	repo, _ := integrationRepo(t)
	ctx := context.Background()
	job := integrationCreateJob(t, repo)

	type result struct {
		applied bool
		err     error
	}

	const workers = 2
	results := make(chan result, workers)
	start := make(chan struct{})
	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, applied, err := repo.Cancel(ctx, job.ID)
			results <- result{applied: applied, err: err}
		}()
	}

	close(start)
	wg.Wait()
	close(results)

	appliedCount := 0
	for r := range results {
		if r.applied {
			appliedCount++
			continue
		}
		if r.err != nil {
			t.Fatalf("unexpected error: %v", r.err)
		}
	}

	if appliedCount != 1 {
		t.Fatalf("applied cancels = %d, want 1", appliedCount)
	}

	got, err := repo.GetByID(ctx, job.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Status != domain.StatusCancelled {
		t.Fatalf("status = %q, want cancelled", got.Status)
	}
}

func TestPostgresGetNotFound(t *testing.T) {
	repo, _ := integrationRepo(t)

	_, err := repo.GetByID(context.Background(), uuid.New())
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("error = %v, want pgx.ErrNoRows", err)
	}
}
