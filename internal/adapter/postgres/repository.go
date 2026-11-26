package postgres

import (
	"context"
	"fmt"
	"github.com/example/jarvis/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"time"
	"uuid"
)

var ErrTransitionNotApplied = fmt.Errorf("postgres: transition not applied: %w", domain.ErrInvalidTransition)

type Repository struct {
	db  *pgxpool.Pool
	cfg *pgxpool.Config
}

func NewRepository() (*Repository, error) {
	cfg, err := createConfig(os.Getenv("DATABASE_URL"))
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

func createConfig(db_url string) (*pgxpool.Config, error) {
	if db_url == "" {
		db_url = "postgres://user:pass@localhost:5432/dbname"
	}

	cfg, err := pgxpool.ParseConfig(db_url)
	if err != nil {
		return nil, err
	}

	cfg.MaxConns = 20
	cfg.MinConns = 2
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

func (p *Repository) Create(ctx context.Context, job *domain.Job) error {
	select {
	case <-ctx.Done():
	default:
	}

	return CreateJob(ctx, p.db, job)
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
		    started_at = CASE
		                     WHEN $2::job_status = 'running' THEN COALESCE(j.started_at, now())
		                     ELSE j.started_at
		                 END,
		    finished_at = CASE
		                      WHEN $2::job_status IN ('succeeded', 'failed', 'cancelled') THEN now()
		                      ELSE j.finished_at
		                  END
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
