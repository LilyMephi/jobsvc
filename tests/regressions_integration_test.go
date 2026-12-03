package tests

import (
	"context"
	"testing"

	"github.com/example/jarvis/internal/domain"
)

func TestRegressionDomainAndSQLCancelFinishAgree(t *testing.T) {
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

	domainJob := &domain.Job{Status: domain.StatusCancelRequested}
	domainAllows := domainJob.TransitionTo(domain.StatusSucceeded)

	sqlApplied, err := repo.Transition(ctx, job.ID, domain.StatusSucceeded, nil)
	if err != nil {
		t.Fatalf("sql transition: %v", err)
	}
	if sqlApplied != domainAllows {
		t.Fatalf("domain and SQL disagree: domain allows succeeded=%v, SQL applies=%v", domainAllows, sqlApplied)
	}
}
