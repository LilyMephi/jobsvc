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

// TODO: реализация порта JobRepository на pgx (условные UPDATE, RowsAffected).
// Отдельная база сетей чтобы валидировать запрос на запуск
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

func (p *Repository) Transition(ctx context.Context, id uuid.UUID, to domain.JobStatus) (applied bool, err error) {
	select {
	case <-ctx.Done():
	default:
	}

	job, err := GetJobByID(ctx, p.db, id)
	if err != nil {
		return false, err
	}

	is_transite := false
	if job.TransitionTo(to) {
		is_transite = true
	}

	return is_transite, UpdateJobStatus(ctx, p.db, id, string(to))
}
