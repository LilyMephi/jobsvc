package domain

type JobStatus string

const (
	StatusPending         JobStatus = "pending"
	StatusQueued          JobStatus = "queued"
	StatusRunning         JobStatus = "running"
	StatusCancelRequested JobStatus = "cancel_requested"
	StatusSucceeded       JobStatus = "succeeded"
	StatusFailed          JobStatus = "failed"
	StatusCancelled       JobStatus = "cancelled"
)

func (s JobStatus) IsTerminal() bool {
	switch s {
	case StatusSucceeded, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}
