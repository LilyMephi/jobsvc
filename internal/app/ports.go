package app

// TODO: порты JobRepository, WorkerManager, Clock.
import (
	"context"
	"github.com/example/jarvis/internal/domain"
	"time"
	"uuid"
)

type JobRepository interface {
	Ping(ctx context.Context) error
	Create(ctx context.Context, job *domain.Job) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error)
	Transition(ctx context.Context, id uuid.UUID, to domain.JobStatus) (applied bool, err error)
}
type WorkerManager interface {
	Start(ctx context.Context, id uuid.UUID, payload string) error
	Cancel(ctx context.Context, id uuid.UUID) error
}
type Clock interface {
	Now() time.Time
}

type systemClock struct{}

func (systemClock) Now() time.Time {
	return time.Now()
}
