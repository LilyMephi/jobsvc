package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
	"github.com/example/jarvis/internal/worker"
)

type ErrorCode string

const (
	CodeInvalidArgument ErrorCode = "invalid_argument"
	CodeNotFound        ErrorCode = "not_found"
	CodeConflict        ErrorCode = "conflict"
	CodeInternal        ErrorCode = "internal"
	CodeUnavailable     ErrorCode = "unavailable"
	CodeCanceled        ErrorCode = "canceled"
	CodeRequestTooLarge ErrorCode = "request_too_large"
)

type APIError struct {
	Status  int
	Code    ErrorCode
	Message string
	cause   error
}

func (e *APIError) Error() string {
	if e.cause != nil {
		return string(e.Code) + ": " + e.cause.Error()
	}
	return string(e.Code) + ": " + e.Message
}

func (e *APIError) Unwrap() error { return e.cause }

func newAPIError(status int, code ErrorCode, message string, cause error) *APIError {
	return &APIError{Status: status, Code: code, Message: message, cause: cause}
}

func invalidArgument(message string, cause error) *APIError {
	return newAPIError(http.StatusBadRequest, CodeInvalidArgument, message, cause)
}

func notFound(message string, cause error) *APIError {
	return newAPIError(http.StatusNotFound, CodeNotFound, message, cause)
}

func conflict(message string, cause error) *APIError {
	return newAPIError(http.StatusConflict, CodeConflict, message, cause)
}

func unavailable(message string, cause error) *APIError {
	return newAPIError(http.StatusServiceUnavailable, CodeUnavailable, message, cause)
}

func requestTooLarge(message string, cause error) *APIError {
	return newAPIError(http.StatusRequestEntityTooLarge, CodeRequestTooLarge, message, cause)
}

func internal(cause error) *APIError {
	return newAPIError(http.StatusInternalServerError, CodeInternal, "internal error", cause)
}

func MapError(err error) *APIError {
	if err == nil {
		return nil
	}

	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr
	}

	switch {
	case errors.Is(err, domain.ErrEmptyModel):
		return invalidArgument("model is required", err)
	case errors.Is(err, domain.ErrInvalidPayload):
		return invalidArgument("payload must be valid JSON", err)
	case errors.Is(err, domain.ErrInvalidPriority):
		return invalidArgument("priority must be between 0 and 10", err)
	case errors.Is(err, domain.ErrInvalidTransition), errors.Is(err, app.ErrCancelFailed):
		return conflict("invalid state transition", err)
	case errors.Is(err, domain.ErrNotFound):
		return notFound("job not found", err)
	case errors.Is(err, domain.ErrConflict):
		return conflict("job already exists", err)
	case errors.Is(err, domain.ErrInvalidArgument):
		return invalidArgument("invalid argument", err)
	case errors.Is(err, domain.ErrUnavailable):
		return unavailable("database is unavailable", err)
	case errors.Is(err, app.ErrWorkerUnavailable),
		errors.Is(err, worker.ErrQueueFull),
		errors.Is(err, worker.ErrManagerClosed),
		errors.Is(err, worker.ErrShutdown):
		return unavailable("service is unavailable", err)
	case errors.Is(err, context.Canceled):
		return newAPIError(499, CodeCanceled, "request canceled", err)
	case errors.Is(err, context.DeadlineExceeded):
		return unavailable("request timed out", err)
	}

	return internal(err)
}
