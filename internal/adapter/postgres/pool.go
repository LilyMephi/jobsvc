package postgres

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Job struct {
	ID           uuid.UUID  `db:"id"`
	Model        string     `db:"model"`
	Payload      []byte     `db:"payload"`
	Status       string     `db:"status"`
	Priority     int        `db:"priority"`
	Version      int64      `db:"version"`
	AttemptCount int        `db:"attempt_count"`
	ErrorMessage *string    `db:"error_message"`
	CreatedAt    time.Time  `db:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"`
	StartedAt    *time.Time `db:"started_at"`
	FinishedAt   *time.Time `db:"finished_at"`
}

const jobColumns = `id, model, payload, status, priority, version, attempt_count, error_message,
	created_at, updated_at, started_at, finished_at`

func GetJobByID(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (*domain.Job, error) {
	job, err := getJob(ctx, pool, `SELECT `+jobColumns+` FROM jobs WHERE id = $1`, id)
	if err != nil {
		return nil, fmt.Errorf("get job %s: %w", id, err)
	}
	return job, nil
}

func GetJobByIdempotencyKey(ctx context.Context, pool *pgxpool.Pool, key string) (*domain.Job, error) {
	job, err := getJob(ctx, pool, `SELECT `+jobColumns+` FROM jobs WHERE idempotency_key = $1`, key)
	if err != nil {
		return nil, fmt.Errorf("get job by idempotency key: %w", err)
	}
	return job, nil
}

func getJob(ctx context.Context, pool *pgxpool.Pool, query string, args ...any) (*domain.Job, error) {
	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		return nil, mapDBError(err)
	}

	job, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Job])
	if err != nil {
		return nil, mapDBError(err)
	}

	return &domain.Job{
		ID:           job.ID,
		Model:        job.Model,
		Payload:      job.Payload,
		Status:       domain.JobStatus(job.Status),
		Priority:     job.Priority,
		Version:      job.Version,
		AttemptCount: job.AttemptCount,
		ErrorMessage: job.ErrorMessage,
		CreatedAt:    job.CreatedAt,
		UpdatedAt:    job.UpdatedAt,
		StartedAt:    job.StartedAt,
		FinishedAt:   job.FinishedAt,
	}, nil
}
