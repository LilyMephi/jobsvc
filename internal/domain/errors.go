package domain

import (
	"errors"
)

var (
	ErrInvalidTransition = errors.New("domain: invalid transition")
	ErrEmptyModel        = errors.New("domain: empty model")
	ErrInvalidPayload    = errors.New("domain: invalid payload")
	ErrInvalidPriority   = errors.New("domain: invalid priority")

	ErrNotFound        = errors.New("domain: not found")
	ErrConflict        = errors.New("domain: conflict")
	ErrInvalidArgument = errors.New("domain: invalid argument")
	ErrUnavailable     = errors.New("domain: unavailable")
)
