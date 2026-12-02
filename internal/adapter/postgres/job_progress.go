package postgres

import (
	"context"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

type JobProgressStore struct {
	repo *Repository
}

func NewJobProgressStore(repo *Repository) *JobProgressStore {
	return &JobProgressStore{repo: repo}
}

func (s *JobProgressStore) MarkRunning(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.repo.Transition(ctx, id, domain.StatusRunning, nil)
}

func (s *JobProgressStore) MarkSucceeded(ctx context.Context, id uuid.UUID) (bool, error) {
	return s.repo.Transition(ctx, id, domain.StatusSucceeded, nil)
}

func (s *JobProgressStore) MarkFailed(ctx context.Context, id uuid.UUID, reason string) (bool, error) {
	var msg *string
	if reason != "" {
		msg = &reason
	}
	return s.repo.Transition(ctx, id, domain.StatusFailed, msg)
}
