package tests

import (
	"errors"
	"math"
	"testing"
	"uuid"

	"github.com/example/jarvis/internal/domain"
)

func TestNewJobBoundaries(t *testing.T) {
	valid := []byte(`{"x":1}`)

	t.Run("empty model", func(t *testing.T) {
		_, err := domain.NewJob("", valid, 0)
		if !errors.Is(err, domain.ErrEmptyModel) {
			t.Fatalf("error = %v, want ErrEmptyModel", err)
		}
	})

	t.Run("invalid payloads", func(t *testing.T) {
		payloads := map[string][]byte{
			"nil":    nil,
			"empty":  {},
			"broken": []byte(`{`),
			"trash":  []byte(`not-json`),
		}
		for name, payload := range payloads {
			t.Run(name, func(t *testing.T) {
				_, err := domain.NewJob("m", payload, 0)
				if !errors.Is(err, domain.ErrInvalidPayload) {
					t.Fatalf("error = %v, want ErrInvalidPayload", err)
				}
			})
		}
	})

	t.Run("valid payloads", func(t *testing.T) {
		payloads := [][]byte{
			[]byte(`null`),
			[]byte(`[]`),
			[]byte(`{}`),
			[]byte(`"s"`),
			[]byte(`0`),
		}
		for _, payload := range payloads {
			if _, err := domain.NewJob("m", payload, 0); err != nil {
				t.Fatalf("payload %q: unexpected error %v", payload, err)
			}
		}
	})

	t.Run("priority extremes", func(t *testing.T) {
		for _, priority := range []int{0, 1, 5, 10} {
			job, err := domain.NewJob("m", valid, priority)
			if err != nil {
				t.Fatalf("priority %d: unexpected error %v", priority, err)
			}
			if job.Priority != priority {
				t.Fatalf("priority = %d, want %d", job.Priority, priority)
			}
		}

		for _, priority := range []int{math.MinInt, -1, 11, math.MaxInt} {
			if _, err := domain.NewJob("m", valid, priority); !errors.Is(err, domain.ErrInvalidPriority) {
				t.Fatalf("priority %d: error = %v, want ErrInvalidPriority", priority, err)
			}
		}
	})

	t.Run("initial state", func(t *testing.T) {
		job, err := domain.NewJob("m", valid, 5)
		if err != nil {
			t.Fatalf("unexpected error %v", err)
		}
		if job.ID == uuid.Nil() {
			t.Fatal("ID must not be nil")
		}
		if job.Status != domain.StatusPending {
			t.Fatalf("status = %q, want %q", job.Status, domain.StatusPending)
		}
		if job.Version != 1 {
			t.Fatalf("version = %d, want 1", job.Version)
		}
		if job.StartedAt != nil || job.FinishedAt != nil {
			t.Fatal("started_at and finished_at must be nil on creation")
		}
	})
}

func TestTransitionMatrix(t *testing.T) {
	type pair struct {
		from domain.JobStatus
		to   domain.JobStatus
	}

	allowed := map[pair]bool{
		{domain.StatusPending, domain.StatusQueued}:            true,
		{domain.StatusPending, domain.StatusCancelled}:         true,
		{domain.StatusQueued, domain.StatusRunning}:            true,
		{domain.StatusQueued, domain.StatusCancelled}:          true,
		{domain.StatusRunning, domain.StatusSucceeded}:         true,
		{domain.StatusRunning, domain.StatusFailed}:            true,
		{domain.StatusRunning, domain.StatusCancelRequested}:   true,
		{domain.StatusCancelRequested, domain.StatusCancelled}: true,
		{domain.StatusCancelRequested, domain.StatusSucceeded}: true,
		{domain.StatusCancelRequested, domain.StatusFailed}:    true,
	}

	statuses := []domain.JobStatus{
		domain.StatusPending,
		domain.StatusQueued,
		domain.StatusRunning,
		domain.StatusCancelRequested,
		domain.StatusSucceeded,
		domain.StatusFailed,
		domain.StatusCancelled,
	}

	for _, from := range statuses {
		for _, to := range statuses {
			from, to := from, to
			want := allowed[pair{from, to}]

			t.Run(string(from)+"->"+string(to), func(t *testing.T) {
				job := &domain.Job{Status: from}
				if got := job.TransitionTo(to); got != want {
					t.Fatalf("TransitionTo(%q, %q) = %v, want %v", from, to, got, want)
				}
				if want {
					wantStatus := to
					if from == domain.StatusCancelRequested &&
						(to == domain.StatusSucceeded || to == domain.StatusFailed) {
						wantStatus = domain.StatusCancelled
					}
					if job.Status != wantStatus {
						t.Fatalf("status = %q, want %q", job.Status, wantStatus)
					}
					return
				}
				if job.Status != from {
					t.Fatalf("status changed to %q, want %q", job.Status, from)
				}
			})
		}
	}
}

func TestTransitionLifecycle(t *testing.T) {
	job := &domain.Job{Status: domain.StatusPending}

	path := []domain.JobStatus{
		domain.StatusQueued,
		domain.StatusRunning,
		domain.StatusCancelRequested,
		domain.StatusCancelled,
	}

	for _, target := range path {
		if !job.TransitionTo(target) {
			t.Fatalf("could not transition to %q", target)
		}
		if job.Status != target {
			t.Fatalf("status = %q, want %q", job.Status, target)
		}
	}
}

func TestNilJobTransition(t *testing.T) {
	var job *domain.Job

	if job.TransitionTo(domain.StatusQueued) {
		t.Fatal("TransitionTo on nil job must return false")
	}
	if job.Cancel() {
		t.Fatal("Cancel on nil job must return false")
	}
}
