package domain

import (
	"errors"
)

var (
	ErrInvalidTransition = errors.New("domain: invalid transition")
	ErrEmptyModel        = errors.New("domain: empty model")
	ErrInvalidPayload    = errors.New("domain: invalid payload")
	ErrInvalidPriority   = errors.New("domain: invalid priority")
)
