package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

type JobService struct {
	repo    JobRepository
	workers WorkerManager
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
	job, _, err := s.CreateJobWithKey(ctx, model, payload, priority, "")
	return job, err
}

// CreateJobWithKey creates a job and, when idempotencyKey is non-empty,
// guarantees that retries with the same key do not create duplicates. The
// boolean result reports whether a new job was created (false on replay).
func (s *JobService) CreateJobWithKey(
	ctx context.Context,
	model string,
	payload []byte,
	priority int,
	idempotencyKey string,
) (*domain.Job, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}

	job, err := domain.NewJob(model, payload, priority)
	if err != nil {
		return nil, false, err
	}

	if idempotencyKey == "" {
		if err := s.repo.Create(ctx, job); err != nil {
			return nil, false, err
		}
		if err := s.dispatch(ctx, job); err != nil {
			return job, true, err
		}
		return job, true, nil
	}

	idempotentRepo, ok := s.repo.(IdempotentJobRepository)
	if !ok {
		return nil, false, fmt.Errorf("create job: repository does not support idempotency")
	}

	stored, created, err := idempotentRepo.CreateWithIdempotency(ctx, job, idempotencyKey)
	if err != nil {
		return nil, false, err
	}

	if !created {
		if !sameRequest(stored, job) {
			return nil, false, fmt.Errorf("%w: idempotency key reused with a different request", domain.ErrConflict)
		}
		// Best-effort re-dispatch: if the original hand-off to the in-memory
		// queue was lost, an idempotent retry can put the job back in flight.
		if stored.Status == domain.StatusPending || stored.Status == domain.StatusQueued {
			if err := s.dispatch(ctx, stored); err != nil {
				return stored, false, err
			}
		}
		return stored, false, nil
	}

	if err := s.dispatch(ctx, job); err != nil {
		return job, true, err
	}
	return job, true, nil
}

func (s *JobService) dispatch(ctx context.Context, job *domain.Job) error {
	if err := s.workers.AddTask(ctx, job.ID, job.Payload); err != nil {
		if errors.Is(err, ErrTaskAlreadyQueued) {
			return nil
		}
		return fmt.Errorf("%w: %w", ErrWorkerUnavailable, err)
	}
	return nil
}

// sameRequest compares the semantic JSON payload (jsonb does not preserve
// whitespace or key order) plus the scalar fields used for creation.
func sameRequest(a, b *domain.Job) bool {
	if a.Model != b.Model || a.Priority != b.Priority {
		return false
	}

	var pa, pb any
	if json.Unmarshal(a.Payload, &pa) != nil {
		return false
	}
	if json.Unmarshal(b.Payload, &pb) != nil {
		return false
	}
	return reflect.DeepEqual(pa, pb)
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
