package tests

import (
	"context"
	"testing"

	"github.com/example/jarvis/internal/domain"
)

func TestPostgresIdempotency(t *testing.T) {
	repo, pool := integrationRepo(t)
	ctx := context.Background()

	newJob := func(payload string) *domain.Job {
		job, err := domain.NewJob("m", []byte(payload), 0)
		if err != nil {
			t.Fatalf("NewJob: %v", err)
		}
		return job
	}

	first, created, err := repo.CreateWithIdempotency(ctx, newJob(`{"a":1}`), "key-1")
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	if !created {
		t.Fatal("first create must report created=true")
	}

	second, created, err := repo.CreateWithIdempotency(ctx, newJob(`{"a":1}`), "key-1")
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if created {
		t.Fatal("replay must report created=false")
	}
	if second.ID != first.ID {
		t.Fatalf("replay id = %s, want %s", second.ID, first.ID)
	}

	third, created, err := repo.CreateWithIdempotency(ctx, newJob(`{"a":1}`), "key-2")
	if err != nil {
		t.Fatalf("second key: %v", err)
	}
	if !created {
		t.Fatal("different key must create a new job")
	}
	if third.ID == first.ID {
		t.Fatal("different key reused the same job")
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM jobs`).Scan(&count); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if count != 2 {
		t.Fatalf("jobs rows = %d, want 2", count)
	}
}
