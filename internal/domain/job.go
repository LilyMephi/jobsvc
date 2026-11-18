package domain

import (
	"encoding/json"
	"fmt"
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

type JobEvent int

const (
	Enqueue JobEvent = iota
	Start
	Finish
	SigToStop
	Cancel
	Failed
)

const (
	MinPriority = 0
	MaxPriority = 10
)

func NewJob(model string, payload []byte, priority int) (*Job, error) {
	if model == "" {
		return nil, ErrEmptyModel
	}
	if payload != nil && !json.Valid(payload) {
		return nil, ErrInvalidPayload
	}
	if priority < MinPriority || priority > MaxPriority {
		return nil, ErrInvalidPriority
	}

	now := time.Now()
	return &Job{
		ID:        uuid.New(),
		Model:     model,
		Payload:   payload,
		Status:    StatusPending,
		Priority:  priority,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (j *Job) TransitionTo(event JobEvent) error {
	if j == nil {
		return ErrNilJob
	}

	next, err := nextStatus(j.Status, event)
	if err != nil {
		return err
	}

	now := time.Now()
	j.Status = next
	j.Version++
	j.UpdatedAt = now

	switch next {
	case StatusRunning:
		j.StartedAt = &now
	case StatusSucceeded, StatusFailed, StatusCancelled:
		j.FinishedAt = &now
	}

	if handler, ok := eventHandlers[event]; ok {
		handler(j)
	}
	return nil
}

func (j *Job) Cancel() error {
	return j.TransitionTo(Cancel)
}

var eventHandlers = map[JobEvent]func(*Job){
	Enqueue:   onEnqueued,
	Start:     onStarted,
	Finish:    onSucceeded,
	Failed:    onFailed,
	Cancel:    onCancelRequested,
	SigToStop: onCancelled,
}

func onEnqueued(*Job)        {}
func onStarted(*Job)         {}
func onSucceeded(*Job)       {}
func onFailed(*Job)          {}
func onCancelRequested(*Job) {}
func onCancelled(*Job)       {}

func nextStatus(current JobStatus, event JobEvent) (JobStatus, error) {
	if current.IsTerminal() {
		return "", fmt.Errorf("%w: status %q is terminal", ErrInvalidTransition, current)
	}

	switch current {
	case StatusPending:
		switch event {
		case Enqueue:
			return StatusQueued, nil
		case Cancel:
			return StatusCancelled, nil
		default:
			return "", fmt.Errorf("%w: event %v in status %q", ErrInvalidTransition, event, current)
		}
	case StatusQueued:
		switch event {
		case Start:
			return StatusRunning, nil
		case Cancel:
			return StatusCancelled, nil
		default:
			return "", fmt.Errorf("%w: event %v in status %q", ErrInvalidTransition, event, current)
		}
	case StatusRunning:
		switch event {
		case Finish:
			return StatusSucceeded, nil
		case Failed:
			return StatusFailed, nil
		case Cancel:
			return StatusCancelRequested, nil
		default:
			return "", fmt.Errorf("%w: event %v in status %q", ErrInvalidTransition, event, current)
		}
	case StatusCancelRequested:
		switch event {
		case SigToStop, Finish:
			return StatusCancelled, nil
		default:
			return "", fmt.Errorf("%w: event %v in status %q", ErrInvalidTransition, event, current)
		}
	default:
		return "", fmt.Errorf("%w: unknown status %q", ErrInvalidTransition, current)
	}
}
