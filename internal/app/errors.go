package app

import "errors"

var (
	ErrCancelFailed      = errors.New("cancel failed")
	ErrWorkerUnavailable = errors.New("worker manager unavailable")

	// ErrTaskAlreadyQueued is returned by the worker adapter when the same task
	// is already registered. Idempotent replays treat it as success.
	ErrTaskAlreadyQueued = errors.New("worker: job is already running")
)
