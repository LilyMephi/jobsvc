package app

import "errors"

var (
	ErrContextStopped = errors.New("app: context is stopped")
	ErrCancelFailed   = errors.New("cancel failed")
)
