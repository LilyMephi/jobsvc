package app

import "errors"

var (
	ErrCancelFailed      = errors.New("cancel failed")
	ErrWorkerUnavailable = errors.New("worker manager unavailable")
)
