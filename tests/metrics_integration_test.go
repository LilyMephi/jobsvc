package tests

import (
	"context"
	"testing"

	"github.com/example/jarvis/internal/domain"
	appmetrics "github.com/example/jarvis/internal/metrics"
)

func TestPostgresTransitionMetricsUseActualStatus(t *testing.T) {
	repo, _ := integrationRepo(t)
	ctx := context.Background()
	job := integrationCreateJob(t, repo)

	if applied, err := repo.Transition(ctx, job.ID, domain.StatusQueued, nil); err != nil || !applied {
		t.Fatalf("pending -> queued: applied=%v err=%v", applied, err)
	}
	if applied, err := repo.Transition(ctx, job.ID, domain.StatusRunning, nil); err != nil || !applied {
		t.Fatalf("queued -> running: applied=%v err=%v", applied, err)
	}
	if applied, err := repo.Transition(ctx, job.ID, domain.StatusCancelRequested, nil); err != nil || !applied {
		t.Fatalf("running -> cancel_requested: applied=%v err=%v", applied, err)
	}

	before, _ := appmetrics.Snapshot()

	applied, err := repo.Transition(ctx, job.ID, domain.StatusSucceeded, nil)
	if err != nil || !applied {
		t.Fatalf("cancel_requested -> succeeded: applied=%v err=%v", applied, err)
	}

	after, _ := appmetrics.Snapshot()
	if after["cancelled"] != before["cancelled"]+1 {
		t.Fatalf("cancelled transitions = %d, want %d", after["cancelled"], before["cancelled"]+1)
	}
	if after["succeeded"] != before["succeeded"] {
		t.Fatalf("succeeded transitions = %d, want %d", after["succeeded"], before["succeeded"])
	}
}
