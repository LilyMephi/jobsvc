package tests

import (
	"errors"
	"testing"

	"github.com/example/jarvis/internal/domain"
)

func TestTransitionTo(t *testing.T) {
	tests := []struct {
		name       string
		status     domain.JobStatus
		target     domain.JobStatus
		wantStatus domain.JobStatus
		want       bool
	}{
		{name: "pending to queued", status: domain.StatusPending, target: domain.StatusQueued, want: true},
		{name: "pending to cancelled", status: domain.StatusPending, target: domain.StatusCancelled, want: true},
		{name: "queued to running", status: domain.StatusQueued, target: domain.StatusRunning, want: true},
		{name: "queued to cancelled", status: domain.StatusQueued, target: domain.StatusCancelled, want: true},
		{name: "running to succeeded", status: domain.StatusRunning, target: domain.StatusSucceeded, want: true},
		{name: "running to failed", status: domain.StatusRunning, target: domain.StatusFailed, want: true},
		{name: "running to cancel requested", status: domain.StatusRunning, target: domain.StatusCancelRequested, want: true},
		{name: "cancel requested to cancelled", status: domain.StatusCancelRequested, target: domain.StatusCancelled, want: true},

		{name: "pending to running", status: domain.StatusPending, target: domain.StatusRunning, want: false},
		{name: "pending to succeeded", status: domain.StatusPending, target: domain.StatusSucceeded, want: false},
		{name: "queued to succeeded", status: domain.StatusQueued, target: domain.StatusSucceeded, want: false},
		{name: "running to queued", status: domain.StatusRunning, target: domain.StatusQueued, want: false},
		{name: "running to cancelled", status: domain.StatusRunning, target: domain.StatusCancelled, want: false},
		{name: "cancel requested to succeeded resolves to cancelled", status: domain.StatusCancelRequested, target: domain.StatusSucceeded, wantStatus: domain.StatusCancelled, want: true},
		{name: "cancel requested to failed resolves to cancelled", status: domain.StatusCancelRequested, target: domain.StatusFailed, wantStatus: domain.StatusCancelled, want: true},
		{name: "succeeded to cancelled", status: domain.StatusSucceeded, target: domain.StatusCancelled, want: false},
		{name: "failed to running", status: domain.StatusFailed, target: domain.StatusRunning, want: false},
		{name: "cancelled to pending", status: domain.StatusCancelled, target: domain.StatusPending, want: false},
		{name: "unknown status", status: domain.JobStatus("unknown"), target: domain.StatusQueued, want: false},
		{name: "unknown target", status: domain.StatusPending, target: domain.JobStatus("unknown"), want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &domain.Job{Status: tt.status}
			if got := job.TransitionTo(tt.target); got != tt.want {
				t.Fatalf("TransitionTo(%q, %q) = %v, want %v", tt.status, tt.target, got, tt.want)
			}
			if tt.want {
				wantStatus := tt.wantStatus
				if wantStatus == "" {
					wantStatus = tt.target
				}
				if job.Status != wantStatus {
					t.Fatalf("status = %q, want %q", job.Status, wantStatus)
				}
				return
			}
			if job.Status != tt.status {
				t.Fatalf("status changed to %q, want %q", job.Status, tt.status)
			}
		})
	}
}

func TestNewJob(t *testing.T) {
	job, err := domain.NewJob("resnet50", []byte(`{"prompt":"hi"}`), 5)
	if err != nil {
		t.Fatalf("NewJob() error = %v", err)
	}
	if job.Status != domain.StatusPending {
		t.Fatalf("NewJob() status = %q, want %q", job.Status, domain.StatusPending)
	}
	if job.Model != "resnet50" || job.Priority != 5 {
		t.Fatalf("NewJob() did not set model/priority: %+v", job)
	}
	if job.Version != 1 {
		t.Fatalf("NewJob() version = %d, want 1", job.Version)
	}

	if _, err := domain.NewJob("", []byte(`{}`), 0); err == nil {
		t.Fatal("NewJob() with empty model: want error")
	}
	if _, err := domain.NewJob("m", []byte(`not json`), 0); err == nil {
		t.Fatal("NewJob() with invalid payload: want error")
	}
	if _, err := domain.NewJob("m", nil, 0); err == nil {
		t.Fatal("NewJob() with nil payload: want error")
	}
}

func TestNewJobPriorityValidation(t *testing.T) {
	for _, priority := range []int{-1, 11} {
		if _, err := domain.NewJob("m", []byte(`{}`), priority); !errors.Is(err, domain.ErrInvalidPriority) {
			t.Fatalf("NewJob() with priority %d: error = %v, want ErrInvalidPriority", priority, err)
		}
	}
}

func TestNewJobDefaultPriority(t *testing.T) {
	job, err := domain.NewJob("m", []byte(`{}`), 0)
	if err != nil {
		t.Fatalf("NewJob() error = %v", err)
	}
	if job.Priority != 0 {
		t.Fatalf("NewJob() default priority = %d, want 0", job.Priority)
	}
}

func TestCancel(t *testing.T) {
	tests := []struct {
		name       string
		status     domain.JobStatus
		wantStatus domain.JobStatus
		want       bool
	}{
		{name: "pending", status: domain.StatusPending, wantStatus: domain.StatusCancelled, want: true},
		{name: "queued", status: domain.StatusQueued, wantStatus: domain.StatusCancelled, want: true},
		{name: "running", status: domain.StatusRunning, wantStatus: domain.StatusCancelRequested, want: true},
		{name: "cancel requested", status: domain.StatusCancelRequested, want: false},
		{name: "succeeded", status: domain.StatusSucceeded, want: false},
		{name: "failed", status: domain.StatusFailed, want: false},
		{name: "cancelled", status: domain.StatusCancelled, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := &domain.Job{Status: tt.status}
			if got := job.Cancel(); got != tt.want {
				t.Fatalf("Cancel() from %q = %v, want %v", tt.status, got, tt.want)
			}
			if tt.want && job.Status != tt.wantStatus {
				t.Fatalf("Cancel() from %q status = %q, want %q", tt.status, job.Status, tt.wantStatus)
			}
		})
	}
}

func TestIsTerminal(t *testing.T) {
	terminal := map[domain.JobStatus]bool{
		domain.StatusSucceeded:       true,
		domain.StatusFailed:          true,
		domain.StatusCancelled:       true,
		domain.StatusPending:         false,
		domain.StatusQueued:          false,
		domain.StatusRunning:         false,
		domain.StatusCancelRequested: false,
	}

	for status, want := range terminal {
		if got := status.IsTerminal(); got != want {
			t.Fatalf("IsTerminal(%q) = %v, want %v", status, got, want)
		}
	}
}
