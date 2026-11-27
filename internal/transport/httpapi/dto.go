package httpapi

import (
	"encoding/json"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

type CreateJobRequest struct {
	Model    string          `json:"model"`
	Payload  json.RawMessage `json:"payload"`
	Priority int             `json:"priority"`
}

func (r CreateJobRequest) Validate() error {
	if r.Model == "" {
		return invalidArgument("model is required", nil)
	}
	if len(r.Payload) == 0 || !json.Valid(r.Payload) {
		return invalidArgument("payload must be valid JSON", nil)
	}
	if r.Priority < 0 || r.Priority > 10 {
		return invalidArgument("priority must be between 0 and 10", nil)
	}
	return nil
}

type JobResponse struct {
	ID           uuid.UUID        `json:"id"`
	Status       domain.JobStatus `json:"status"`
	AttemptCount int              `json:"attempt_count"`
	CreatedAt    time.Time        `json:"created_at"`
	UpdatedAt    time.Time        `json:"updated_at"`
	StartedAt    *time.Time       `json:"started_at,omitempty"`
	FinishedAt   *time.Time       `json:"finished_at,omitempty"`
	Error        *string          `json:"error,omitempty"`
}

type JobCancelResponse struct {
	ID     uuid.UUID        `json:"id"`
	Status domain.JobStatus `json:"status"`
}

type HealthResponse struct {
	Status string `json:"status"`
}

type HomeResponse struct {
	Service   string            `json:"service"`
	Version   string            `json:"version"`
	Endpoints map[string]string `json:"endpoints"`
}

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ErrorResponse struct {
	Error Error `json:"error"`
}
