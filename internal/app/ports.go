package app

import (
	"context"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

type JobRepository interface {
	Ping(ctx context.Context) error
	Create(ctx context.Context, job *domain.Job) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error)
	Cancel(ctx context.Context, id uuid.UUID) (status domain.JobStatus, applied bool, err error)
}

type WorkerManager interface {
	AddTask(ctx context.Context, id uuid.UUID, payload []byte) error

	Cancel(id uuid.UUID) (found bool, err error)

	Shutdown(ctx context.Context) error
}
