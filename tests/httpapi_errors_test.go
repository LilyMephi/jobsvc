package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
	"github.com/example/jarvis/internal/transport/httpapi"
)

func TestHTTPMapError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   httpapi.ErrorCode
	}{
		{name: "empty model", err: domain.ErrEmptyModel, wantStatus: 400, wantCode: httpapi.CodeInvalidArgument},
		{name: "invalid payload", err: domain.ErrInvalidPayload, wantStatus: 400, wantCode: httpapi.CodeInvalidArgument},
		{name: "invalid priority", err: domain.ErrInvalidPriority, wantStatus: 400, wantCode: httpapi.CodeInvalidArgument},
		{name: "invalid transition", err: domain.ErrInvalidTransition, wantStatus: 409, wantCode: httpapi.CodeConflict},
		{name: "cancel failed", err: app.ErrCancelFailed, wantStatus: 409, wantCode: httpapi.CodeConflict},
		{name: "no rows", err: domain.ErrNotFound, wantStatus: 404, wantCode: httpapi.CodeNotFound},
		{name: "conflict", err: domain.ErrConflict, wantStatus: 409, wantCode: httpapi.CodeConflict},
		{name: "invalid argument", err: domain.ErrInvalidArgument, wantStatus: 400, wantCode: httpapi.CodeInvalidArgument},
		{name: "unavailable", err: domain.ErrUnavailable, wantStatus: 503, wantCode: httpapi.CodeUnavailable},
		{name: "context stopped", err: app.ErrWorkerUnavailable, wantStatus: 503, wantCode: httpapi.CodeUnavailable},
		{name: "client canceled", err: context.Canceled, wantStatus: 499, wantCode: httpapi.CodeCanceled},
		{name: "deadline exceeded", err: context.DeadlineExceeded, wantStatus: 503, wantCode: httpapi.CodeUnavailable},
		{name: "unknown", err: errors.New("boom"), wantStatus: 500, wantCode: httpapi.CodeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := httpapi.MapError(tt.err)
			if got == nil {
				t.Fatal("MapError returned nil")
			}
			if got.Status != tt.wantStatus {
				t.Fatalf("status = %d, want %d", got.Status, tt.wantStatus)
			}
			if got.Code != tt.wantCode {
				t.Fatalf("code = %q, want %q", got.Code, tt.wantCode)
			}
		})
	}
}

func TestHTTPMapErrorNilAndUnwrap(t *testing.T) {
	if got := httpapi.MapError(nil); got != nil {
		t.Fatalf("MapError(nil) = %v, want nil", got)
	}

	apiErr := httpapi.MapError(domain.ErrEmptyModel)
	if apiErr == nil {
		t.Fatal("MapError returned nil")
	}
	if !errors.Is(apiErr, domain.ErrEmptyModel) {
		t.Fatal("APIError must unwrap to the original cause")
	}
	if apiErr.Error() == "" {
		t.Fatal("APIError.Error() must not be empty")
	}
}
