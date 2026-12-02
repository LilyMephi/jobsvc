package app

import (
	"context"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

type JobService struct {
	repo    JobRepository
	workers WorkerManager
}

type Runner interface {
	ID() uuid.UUID
	Run() error
}

func NewJobService(repo JobRepository, workers WorkerManager) *JobService {
	return &JobService{repo: repo, workers: workers}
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

	// The local worker manager has no separate scheduler, so a new job is
	// persisted directly in queued state and handed to a worker right away.
	job.Status = domain.StatusQueued
	if err := s.repo.Create(ctx, job); err != nil {
		return nil, err
	}

	if err := s.workers.AddTask(ctx, job.ID, job.Payload); err != nil {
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

	status, applied, err := s.repo.Cancel(ctx, id)
	if err != nil {
		return domain.StatusFailed, err
	}
	if !applied {
		return s.cancelAfterRace(ctx, id)
	}

	// Signal the worker only when the database really moved the job to
	// cancel_requested; pending/queued jobs are cancelled without a signal.
	if status == domain.StatusCancelRequested {
		if _, err := s.workers.Cancel(id); err != nil {
			return domain.StatusFailed, err
		}
	}

	return status, nil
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
