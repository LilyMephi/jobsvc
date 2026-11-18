package tests

import (
	"testing"

	"github.com/example/jarvis/internal/domain"
)

func TestTransitionTo(t *testing.T) {
	tests := []struct {
		name    string
		status  domain.JobStatus
		event   domain.JobEvent
		wantErr bool
	}{
		{name: "pending enqueue", status: domain.StatusPending, event: domain.Enqueue},
		{name: "pending cancel", status: domain.StatusPending, event: domain.Cancel},

		{name: "queued start", status: domain.StatusQueued, event: domain.Start},
		{name: "queued cancel", status: domain.StatusQueued, event: domain.Cancel},

		{name: "running finish", status: domain.StatusRunning, event: domain.Finish},
		{name: "running failed", status: domain.StatusRunning, event: domain.Failed},
		{name: "running cancel", status: domain.StatusRunning, event: domain.Cancel},

		{name: "cancel requested sig to stop", status: domain.StatusCancelRequested, event: domain.SigToStop},
		{name: "cancel requested finish", status: domain.StatusCancelRequested, event: domain.Finish},

		{name: "pending start", status: domain.StatusPending, event: domain.Start, wantErr: true},
		{name: "pending finish", status: domain.StatusPending, event: domain.Finish, wantErr: true},
		{name: "pending failed", status: domain.StatusPending, event: domain.Failed, wantErr: true},
		{name: "pending sig to stop", status: domain.StatusPending, event: domain.SigToStop, wantErr: true},

		{name: "queued enqueue", status: domain.StatusQueued, event: domain.Enqueue, wantErr: true},
		{name: "queued finish", status: domain.StatusQueued, event: domain.Finish, wantErr: true},
		{name: "queued failed", status: domain.StatusQueued, event: domain.Failed, wantErr: true},
		{name: "queued sig to stop", status: domain.StatusQueued, event: domain.SigToStop, wantErr: true},

		{name: "running enqueue", status: domain.StatusRunning, event: domain.Enqueue, wantErr: true},
		{name: "running start", status: domain.StatusRunning, event: domain.Start, wantErr: true},
		{name: "running sig to stop", status: domain.StatusRunning, event: domain.SigToStop, wantErr: true},

		{name: "cancel requested enqueue", status: domain.StatusCancelRequested, event: domain.Enqueue, wantErr: true},
		{name: "cancel requested start", status: domain.StatusCancelRequested, event: domain.Start, wantErr: true},
		{name: "cancel requested failed", status: domain.StatusCancelRequested, event: domain.Failed, wantErr: true},
		{name: "cancel requested cancel", status: domain.StatusCancelRequested, event: domain.Cancel, wantErr: true},

		{name: "succeeded enqueue", status: domain.StatusSucceeded, event: domain.Enqueue, wantErr: true},
		{name: "succeeded cancel", status: domain.StatusSucceeded, event: domain.Cancel, wantErr: true},
		{name: "failed finish", status: domain.StatusFailed, event: domain.Finish, wantErr: true},
		{name: "cancelled start", status: domain.StatusCancelled, event: domain.Start, wantErr: true},
		{name: "unknown status", status: domain.JobStatus("unknown"), event: domain.Enqueue, wantErr: true},
		{name: "unknown event", status: domain.StatusPending, event: domain.JobEvent(999), wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := domain.Job{Status: tt.status}
			err := job.TransitionTo(tt.event)
			if (err != nil) != tt.wantErr {
				t.Fatalf("TransitionTo(%q, %d) error = %v, wantErr = %v", tt.status, tt.event, err, tt.wantErr)
			}
			if !tt.wantErr && job.Status == tt.status {
				t.Fatalf("TransitionTo(%q, %d) did not change status", tt.status, tt.event)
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
	if job.Version != 1 || job.CreatedAt.IsZero() || job.UpdatedAt.IsZero() {
		t.Fatalf("NewJob() did not initialize version/timestamps: %+v", job)
	}

	if _, err := domain.NewJob("", []byte(`{}`), 0); err == nil {
		t.Fatal("NewJob() with empty model: want error")
	}
	if _, err := domain.NewJob("m", []byte(`not json`), 0); err == nil {
		t.Fatal("NewJob() with invalid payload: want error")
	}
	if _, err := domain.NewJob("m", []byte(`{}`), -1); err == nil {
		t.Fatal("NewJob() with negative priority: want error")
	}
	if _, err := domain.NewJob("m", []byte(`{}`), 11); err == nil {
		t.Fatal("NewJob() with priority > 10: want error")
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
		wantErr    bool
	}{
		{name: "pending", status: domain.StatusPending, wantStatus: domain.StatusCancelled},
		{name: "queued", status: domain.StatusQueued, wantStatus: domain.StatusCancelled},
		{name: "running", status: domain.StatusRunning, wantStatus: domain.StatusCancelRequested},
		{name: "cancel requested", status: domain.StatusCancelRequested, wantErr: true},
		{name: "succeeded", status: domain.StatusSucceeded, wantErr: true},
		{name: "failed", status: domain.StatusFailed, wantErr: true},
		{name: "cancelled", status: domain.StatusCancelled, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := domain.Job{Status: tt.status}
			err := job.Cancel()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Cancel() from %q error = %v, wantErr = %v", tt.status, err, tt.wantErr)
			}
			if !tt.wantErr && job.Status != tt.wantStatus {
				t.Fatalf("Cancel() from %q status = %q, want %q", tt.status, job.Status, tt.wantStatus)
			}
		})
	}
}
