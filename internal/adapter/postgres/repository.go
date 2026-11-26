package postgres

import (
	"context"
	"fmt"
	"github.com/example/jarvis/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
	"uuid"
)

var ErrTransitionNotApplied = fmt.Errorf("postgres: transition not applied: %w", domain.ErrInvalidTransition)

type Repository struct {
	db  *pgxpool.Pool
	cfg *pgxpool.Config
}

func NewRepository(databaseURL string, maxConns int32) (*Repository, error) {
	cfg, err := createConfig(databaseURL, maxConns)
	if err != nil {
		return nil, fmt.Errorf("create config: %w", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return &Repository{db: pool, cfg: cfg}, nil
}

func createConfig(databaseURL string, maxConns int32) (*pgxpool.Config, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("database url is empty")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}

	cfg.MaxConns = maxConns
	cfg.MinConns = min(2, maxConns)
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 30 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	return cfg, nil
}

func (p *Repository) Ping(ctx context.Context) error {
	if err := p.db.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}

	return nil
}

func (p *Repository) Close() {
	if p.db != nil {
		p.db.Close()
	}
}

func (p *Repository) MarkStarted(ctx context.Context, id uuid.UUID, at time.Time) error {
	const query = `UPDATE job SET started_at = $2, updated_at = now() WHERE id = $1`
	if _, err := p.db.Exec(ctx, query, id, at); err != nil {
		return fmt.Errorf("postgres: mark started %s: %w", id, err)
	}
	return nil
}

func (p *Repository) MarkFinished(ctx context.Context, id uuid.UUID, at time.Time) error {
	const query = `UPDATE job SET finished_at = $2, updated_at = now() WHERE id = $1`
	if _, err := p.db.Exec(ctx, query, id, at); err != nil {
		return fmt.Errorf("postgres: mark finished %s: %w", id, err)
	}
	return nil
}

func (p *Repository) MarkFailed(ctx context.Context, id uuid.UUID, at time.Time, reason string) error {
	const query = `
		UPDATE job
		SET status = 'failed',
		    error_message = $3,
		    finished_at = $2,
		    updated_at = now(),
		    version_job = version_job + 1
		WHERE id = $1
		  AND status NOT IN ('succeeded', 'failed', 'cancelled')`
	if _, err := p.db.Exec(ctx, query, id, at, reason); err != nil {
		return fmt.Errorf("postgres: mark failed %s: %w", id, err)
	}
	return nil
}

func (p *Repository) Create(ctx context.Context, job *domain.Job) error {
	if err := CreateJob(ctx, p.db, job); err != nil {
		return err
	}

	stored, err := GetJobByID(ctx, p.db, job.ID)
	if err != nil {
		return fmt.Errorf("postgres: read created job: %w", err)
	}

	job.CreatedAt = stored.CreatedAt
	job.UpdatedAt = stored.UpdatedAt
	job.Version = stored.Version

	return nil
}

func (p *Repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	select {
	case <-ctx.Done():
	default:
	}

	return GetJobByID(ctx, p.db, id)
}

func (p *Repository) Transition(ctx context.Context, id uuid.UUID, to domain.JobStatus) (bool, error) {
	const query = `
		UPDATE job AS j
		SET status = $2::job_status,
		    updated_at = now(),
		    version_job = j.version_job + 1
		WHERE j.id = $1
		  AND (
		         (j.status = 'pending'              AND $2::job_status = 'queued')
		      OR (j.status = 'queued'               AND $2::job_status = 'running')
		      OR (j.status = 'running'              AND $2::job_status IN ('succeeded', 'failed', 'cancel_requested'))
		      OR (j.status IN ('pending', 'queued') AND $2::job_status = 'cancelled')
		      OR (j.status = 'cancel_requested'     AND $2::job_status = 'cancelled')
		  )`

	tag, err := p.db.Exec(ctx, query, id, string(to))
	if err != nil {
		return false, fmt.Errorf("postgres: update job %s status: %w", id, err)
	}

	if tag.RowsAffected() == 0 {
		return false, ErrTransitionNotApplied
	}

	return true, nil
}
