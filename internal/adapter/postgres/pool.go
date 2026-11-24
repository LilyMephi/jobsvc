package postgres

import (
	"context"
	"errors"
	"fmt"
	"github.com/example/jarvis/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
	"uuid"
)

type Job struct {
	ID           uuid.UUID  `db:"id"`
	Model        string     `db:"model_name"`
	Payload      []byte     `db:"payload"`
	Status       string     `db:"status"`
	Priority     int        `db:"priority"`
	Version      int64      `db:"version_job"`
	AttemptCount int        `db:"atempt_job"`
	ErrorMessage *string    `db:"error_message"`
	CreatedAt    time.Time  `db:"created_at"`
	UpdatedAt    time.Time  `db:"updated_at"`
	StartedAt    *time.Time `db:"started_at"`
	FinishedAt   *time.Time `db:"finished_at"`
}

func CreateJob(ctx context.Context, pool *pgxpool.Pool, modelName string, payload []byte, status string, priority int) (*domain.Job, error) {
	query := `
		SELECT 
			id, model_name, payload, status, priority,
			atempt_job, error_message
		FROM insert_job($1, $2, $3, $4)
	`

	var j domain.Job
	err := pool.QueryRow(ctx, query, modelName, payload, status, priority).Scan(
		&j.ID,
		&j.Model,
		&j.Payload,
		&j.Status,
		&j.Priority,
		&j.AttemptCount,
		&j.ErrorMessage,
	)
	if err != nil {
		return nil, fmt.Errorf("execute insert_job: %w", err)
	}

	return &j, nil
}

func UpdateJobStatus(ctx context.Context, pool *pgxpool.Pool, jobID uuid.UUID, newStatus string) error {
	query := `SELECT update_order_status($1, $2::job_status)`

	var affected int
	if err := pool.QueryRow(ctx, query, jobID, newStatus).Scan(&affected); err != nil {
		return fmt.Errorf("ошибка обновления статуса задачи %s: %w", jobID, err)
	}
	if affected == 0 {
		return fmt.Errorf("переход в статус %s для задачи %s не применён: %w", newStatus, jobID, pgx.ErrNoRows)
	}

	return nil
}

func GetJobByID(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (domain.Job, error) {
	query := `
		SELECT id, model_name, payload, status, priority, version_job, atempt_job, error_message,
		       created_at, updated_at, started_at, finished_at
		FROM job
		WHERE id = $1
	`

	rows, err := pool.Query(ctx, query, id)
	if err != nil {
		return domain.Job{}, fmt.Errorf("ошибка выполнения запроса: %w", err)
	}

	job, err := pgx.CollectOneRow(rows, pgx.RowToStructByName[Job])
	if err != nil {
		// Проверяем, не пустой ли результат вернула БД
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Job{}, err
		}
		return domain.Job{}, fmt.Errorf("ошибка маппинга строки: %w", err)
	}

	return domain.Job{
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
