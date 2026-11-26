package app

import (
	"context"
	// "errors"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

type JobService struct {
	repo    JobRepository // сохранение/чтение в Postgres
	workers WorkerManager // запуск/отмена работы
	clock   Clock         // источник времени
}

func NewJobService(repo JobRepository, workers WorkerManager, clock Clock) *JobService {
	if clock == nil {
		clock = systemClock{}
	}
	return &JobService{repo: repo, workers: workers, clock: clock}
}

func (s *JobService) Ping(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	return s.repo.Ping(ctx)
}

func (s *JobService) CreateJob(ctx context.Context, model string, payload []byte, priority int) (*domain.Job, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	job, err := domain.NewJob(model, payload, priority)
	if err != nil {
		return nil, err
	}

	err = s.repo.Create(ctx, job)
	if err != nil {
		return nil, err
	}

	err = s.workers.Start(ctx, job.ID, string(payload))
	return job, err
}

func (s *JobService) GetJob(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	job, err := s.repo.GetByID(ctx, id)
	return job, err

}

func (s *JobService) CancelJob(ctx context.Context, id uuid.UUID) (domain.JobStatus, error) {
	select {
	case <-ctx.Done():
		return domain.StatusFailed, ctx.Err()
	default:
	}

	job, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return domain.StatusFailed, err
	}

	stat := domain.StatusCancelled

	if job.Status == domain.StatusRunning {
		stat = domain.StatusCancelRequested
	}

	is_transit, err := s.repo.Transition(ctx, id, stat)
	if !is_transit || err != nil {
		if err == nil {
			return domain.StatusFailed, ErrCancelFailed
		}
		return domain.StatusFailed, err
	}

	err = s.workers.Cancel(ctx, id)
	if err != nil {
		return domain.StatusFailed, err
	}

	return stat, err
}
