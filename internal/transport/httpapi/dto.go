package httpapi

import (
	"github.com/example/jarvis/internal/domain"
	"time"
	"uuid"
)

// TODO: DTO запросов и ответов HTTP API.

type CreateJobRequest struct {
	Model    string `json:"model"`
	Payload  []byte `json:"payload"`
	Priority int    `json:"priority"`
}

type JobResponse struct {
	ID         uuid.UUID        `json:"id"`
	Status     domain.JobStatus `json:"status"`
	Error      *string          `json:"error,omitempty"`
	StartedAt  time.Time        `json:"started_at"`
	FinishedAt *time.Time       `json:"finished_at,omitempty"`
}
type Error struct {
	Code int    `json:"code"`
	Mess string `json:"mess"`
}

type ErrorResponse struct {
	Err Error `json:"eode"`
}
