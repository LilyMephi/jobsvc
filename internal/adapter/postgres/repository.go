package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/domain"
	"github.com/example/jarvis/internal/metrics"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

const (
	startupTimeout        = 10 * time.Second
	defaultConnectTimeout = 5 * time.Second
)

func NewRepository(databaseURL string, maxConns int32) (*Repository, error) {
	cfg, err := createConfig(databaseURL, maxConns)
	if err != nil {
		return nil, fmt.Errorf("create config: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), startupTimeout)
	defer cancel()

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	if err := Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply migrations: %w", err)
	}

	return &Repository{db: pool}, nil
}

func createConfig(databaseURL string, maxConns int32) (*pgxpool.Config, error) {
	if databaseURL == "" {
		return nil, fmt.Errorf("database url is empty")
	}

	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, err
	}

	cfg.MaxConnLifetimeJitter = cfg.MaxConnLifetime / 10
	if cfg.ConnConfig.ConnectTimeout <= 0 {
		cfg.ConnConfig.ConnectTimeout = defaultConnectTimeout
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
		metrics.IncDBError("ping")
		return fmt.Errorf("%w: ping database: %w", domain.ErrUnavailable, err)
	}
	return nil
}

func (p *Repository) Close() {
	if p.db != nil {
		p.db.Close()
	}
}

// Create inserts a job in a single round-trip and returns DB-generated values.
func (p *Repository) Create(ctx context.Context, job *domain.Job) error {
	_, _, err := p.CreateWithIdempotency(ctx, job, "")
	return err
}

// CreateWithIdempotency inserts a job and, when key is non-empty, makes the
// insert idempotent: a concurrent or repeated request with the same key gets
// the already stored job and created=false instead of a duplicate row.
func (p *Repository) CreateWithIdempotency(
	ctx context.Context,
	job *domain.Job,
	key string,
) (*domain.Job, bool, error) {
	const query = `
		INSERT INTO jobs (id, model, payload, status, priority, version, idempotency_key)
		VALUES ($1, $2, $3, $4::job_status, $5, 1, NULLIF($6, ''))
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING created_at, updated_at, version`

	err := p.db.QueryRow(ctx, query,
		job.ID, job.Model, job.Payload, string(job.Status), job.Priority, key,
	).Scan(&job.CreatedAt, &job.UpdatedAt, &job.Version)
	if err == nil {
		return job, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		metrics.IncDBError("create")
		return nil, false, fmt.Errorf("create job %s: %w", job.ID, mapDBError(err))
	}

	existing, getErr := GetJobByIdempotencyKey(ctx, p.db, key)
	if getErr != nil {
		metrics.IncDBError("get")
		return nil, false, fmt.Errorf("get job by idempotency key: %w", getErr)
	}
	return existing, false, nil
}

func (p *Repository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Job, error) {
	job, err := GetJobByID(ctx, p.db, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		metrics.IncDBError("get")
	}
	return job, err
}

// Cancel atomically moves a cancellable job to the next cancellation state.
// The returned status is the state stored in the database, so the caller
// never needs a separate read to decide whether to signal a worker.
func (p *Repository) Cancel(ctx context.Context, id uuid.UUID) (domain.JobStatus, bool, error) {
	const query = `
		UPDATE jobs
		SET status = CASE
		               WHEN status IN ('pending', 'queued') THEN 'cancelled'::job_status
		               WHEN status = 'running' THEN 'cancel_requested'::job_status
		               ELSE status
		             END,
		    finished_at = CASE
		                    WHEN status IN ('pending', 'queued') THEN now()
		                    ELSE finished_at
		                  END,
		    updated_at = now(),
		    version = version + 1
		WHERE id = $1
		  AND status IN ('pending', 'queued', 'running')
		RETURNING status`

	var status string
	err := p.db.QueryRow(ctx, query, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		metrics.IncDBError("cancel")
		return "", false, fmt.Errorf("cancel job %s: %w", id, mapDBError(err))
	}

	metrics.IncJobTransition(status)
	return domain.JobStatus(status), true, nil
}

// Transition is the single entry point for all state-machine transitions.
// It validates the target status and lets the database guard enforce which
// current state may move to it. Cancellation wins over completion: finishing
// a job that is already in cancel_requested resolves to cancelled.
func (p *Repository) Transition(ctx context.Context, id uuid.UUID, to domain.JobStatus, errMsg *string) (bool, error) {
	switch to {
	case domain.StatusQueued, domain.StatusRunning, domain.StatusSucceeded,
		domain.StatusFailed, domain.StatusCancelRequested, domain.StatusCancelled:
	default:
		return false, fmt.Errorf("invalid target status %q", to)
	}

	const query = `
		UPDATE jobs AS j
		SET status = CASE
		               WHEN j.status = 'cancel_requested'
		                    AND $2::job_status IN ('succeeded', 'failed')
		                 THEN 'cancelled'::job_status
		               ELSE $2::job_status
		             END,
		    started_at = CASE
		                   WHEN $2::job_status = 'running' THEN COALESCE(j.started_at, now())
		                   ELSE j.started_at
		                 END,
		    finished_at = CASE
		                    WHEN j.status = 'cancel_requested'
		                         AND $2::job_status IN ('succeeded', 'failed')
		                      THEN now()
		                    WHEN $2::job_status IN ('succeeded', 'failed', 'cancelled')
		                      THEN now()
		                    ELSE j.finished_at
		                  END,
		    error_message = CASE
		                      WHEN j.status = 'cancel_requested' THEN j.error_message
		                      WHEN $2::job_status = 'failed' THEN $3
		                      ELSE j.error_message
		                    END,
		    attempt_count = CASE
		                      WHEN $2::job_status = 'running' THEN j.attempt_count + 1
		                      ELSE j.attempt_count
		                    END,
		    updated_at = now(),
		    version = j.version + 1
		WHERE j.id = $1
		  AND (
		         (j.status = 'pending'          AND $2::job_status IN ('queued', 'cancelled'))
		      OR (j.status = 'queued'           AND $2::job_status IN ('running', 'cancelled'))
		      OR (j.status = 'running'          AND $2::job_status IN ('succeeded', 'failed', 'cancel_requested'))
		      OR (j.status = 'cancel_requested' AND $2::job_status IN ('cancelled', 'succeeded', 'failed'))
		  )`

	var status string
	err := p.db.QueryRow(ctx, query+"\n\t\tRETURNING status", id, string(to), errMsg).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		metrics.IncDBError("transition")
		return false, fmt.Errorf("transition job %s: %w", id, mapDBError(err))
	}

	metrics.IncJobTransition(status)
	return true, nil
}
