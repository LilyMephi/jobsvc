package app

import (
	"context"
	"errors"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

type JobService struct {
	repo    JobRepository
	workers WorkerManager
	clock   Clock
}

func NewJobService(repo JobRepository, workers WorkerManager, clock Clock) *JobService {
	if clock == nil {
		clock = systemClock{}
	}
	return &JobService{repo: repo, workers: workers, clock: clock}
}

func (s *JobService) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return s.repo.Ping(ctx)
}

func (s *JobService) CreateJob(ctx context.Context, model string, payload []byte, priority int) (*domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	job, err := domain.NewJob(model, payload, priority)
	if err != nil {
		return nil, err
	}

	now := s.clock.Now()
	job.CreatedAt = now
	job.UpdatedAt = now

	if err := s.repo.Create(ctx, job); err != nil {
		return nil, err
	}

	if err := s.workers.Start(ctx, job.ID, job.Payload); err != nil {
		return job, err
	}

	return job, nil
}

func (s *JobService) GetJob(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return s.repo.GetByID(ctx, id)
}

func (s *JobService) CancelJob(ctx context.Context, id uuid.UUID) (domain.JobStatus, error) {
	if err := ctx.Err(); err != nil {
		return domain.StatusFailed, err
	}

	job, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.StatusFailed, err
	}

	switch job.Status {
	case domain.StatusCancelled:
		return domain.StatusCancelled, nil
	case domain.StatusCancelRequested:
		return domain.StatusCancelRequested, nil
	case domain.StatusSucceeded, domain.StatusFailed:
		return domain.StatusFailed, ErrCancelFailed
	}

	target := domain.StatusCancelled
	if job.Status == domain.StatusRunning {
		target = domain.StatusCancelRequested
	}

	applied, err := s.repo.Transition(ctx, id, target)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidTransition) {
			return s.cancelAfterRace(ctx, id)
		}
		return domain.StatusFailed, err
	}
	if !applied {
		return domain.StatusFailed, ErrCancelFailed
	}

	if target == domain.StatusCancelRequested {
		if err := s.workers.Cancel(ctx, id); err != nil {
			return domain.StatusFailed, err
		}
	}

	return target, nil
}

func (s *JobService) cancelAfterRace(ctx context.Context, id uuid.UUID) (domain.JobStatus, error) {
	job, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.StatusFailed, err
	}

	switch job.Status {
	case domain.StatusCancelled:
		return domain.StatusCancelled, nil
	case domain.StatusCancelRequested:
		return domain.StatusCancelRequested, nil
	default:
		return domain.StatusFailed, ErrCancelFailed
	}
}
