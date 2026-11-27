package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type ErrorCode string

const (
	CodeInvalidArgument ErrorCode = "invalid_argument"
	CodeNotFound        ErrorCode = "not_found"
	CodeConflict        ErrorCode = "conflict"
	CodeInternal        ErrorCode = "internal"
	CodeUnavailable     ErrorCode = "unavailable"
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
	case errors.Is(err, pgx.ErrNoRows):
		return notFound("job not found", err)
	case errors.Is(err, app.ErrWorkerUnavailable):
		return unavailable("service is shutting down", err)
	case errors.Is(err, context.DeadlineExceeded):
		return unavailable("request timed out", err)
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505":
			return conflict("job already exists", err)
		case strings.HasPrefix(pgErr.Code, "22"):
			return invalidArgument("invalid argument", err)
		case isUnavailableSQLState(pgErr.Code):
			return unavailable("database is unavailable", err)
		}
	}

	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		return unavailable("database is unavailable", err)
	}

	return internal(err)
}

func isUnavailableSQLState(code string) bool {
	return strings.HasPrefix(code, "08") ||
		strings.HasPrefix(code, "53") ||
		strings.HasPrefix(code, "57")
}
