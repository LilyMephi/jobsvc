package domain

import (
	"encoding/json"
	"time"
	"uuid"
)

type Job struct {
	ID           uuid.UUID
	Model        string
	Payload      []byte
	Status       JobStatus
	Priority     int
	Version      int64
	AttemptCount int
	ErrorMessage *string
	CreatedAt    time.Time
	UpdatedAt    time.Time
	StartedAt    *time.Time
	FinishedAt   *time.Time
}

const (
	MinPriority = 0
	MaxPriority = 10
)

func NewJob(model string, payload []byte, priority int) (*Job, error) {
	if model == "" {
		return nil, ErrEmptyModel
	}
	if priority < MinPriority || priority > MaxPriority {
		return nil, ErrInvalidPriority
	}
	if !json.Valid(payload) {
		return nil, ErrInvalidPayload
	}

	return &Job{
		ID:       uuid.New(),
		Model:    model,
		Payload:  append([]byte(nil), payload...),
		Status:   StatusPending,
		Priority: priority,
		Version:  1,
	}, nil
}

func (j *Job) TransitionTo(target JobStatus) bool {
	if j == nil {
		return false
	}
	// Cancellation has priority over completion: finishing a job that is
	// already in cancel_requested resolves to cancelled, matching the SQL
	// guard in the repository.
	if j.Status == StatusCancelRequested && (target == StatusSucceeded || target == StatusFailed) {
		j.Status = StatusCancelled
		return true
	}
	if !canTransition(j.Status, target) {
		return false
	}
	j.Status = target
	return true
}

func (j *Job) Cancel() bool {
	if j == nil {
		return false
	}
	switch j.Status {
	case StatusPending, StatusQueued:
		return j.TransitionTo(StatusCancelled)
	case StatusRunning:
		return j.TransitionTo(StatusCancelRequested)
	default:
		return false
	}
}

func canTransition(from, to JobStatus) bool {
	switch from {
	case StatusPending:
		return to == StatusQueued || to == StatusCancelled
	case StatusQueued:
		return to == StatusRunning || to == StatusCancelled
	case StatusRunning:
		return to == StatusSucceeded || to == StatusFailed || to == StatusCancelRequested
	case StatusCancelRequested:
		return to == StatusCancelled
	default:
		return false
	}
}
