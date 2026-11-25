package tests

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
)

type fakeClock struct {
	now time.Time
}

func (c fakeClock) Now() time.Time { return c.now }

type mockRepo struct {
	mu                sync.Mutex
	createCalls       int
	createErr         error
	created           []*domain.Job
	getCalls          int
	getJob            *domain.Job
	getErr            error
	transitionCalls   int
	transitionApplied bool
	transitionErr     error
}

func (r *mockRepo) Create(_ context.Context, job *domain.Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.createCalls++
	r.created = append(r.created, job)
	return r.createErr
}

func (r *mockRepo) GetByID(_ context.Context, _ uuid.UUID) (*domain.Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.getCalls++
	return r.getJob, r.getErr
}

func (r *mockRepo) Transition(_ context.Context, _ uuid.UUID, _ domain.JobStatus) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.transitionCalls++
	return r.transitionApplied, r.transitionErr
}

type mockWorkers struct {
	mu          sync.Mutex
	startCalls  int
	startErr    error
	cancelCalls int
	cancelErr   error
}

func (w *mockWorkers) Start(_ context.Context, _ uuid.UUID) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.startCalls++
	return w.startErr
}

func (w *mockWorkers) Cancel(_ context.Context, _ uuid.UUID) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cancelCalls++
	return w.cancelErr
}

func TestJobServiceCreateJobSuccess(t *testing.T) {
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	repo := &mockRepo{}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers, fakeClock{now: now})

	job, err := svc.CreateJob(context.Background(), "m", []byte(`{}`), 5)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if job == nil {
		t.Fatal("job is nil")
	}
	if job.Status != domain.StatusPending {
		t.Fatalf("status = %q, want pending", job.Status)
	}
	if job.Priority != 5 {
		t.Fatalf("priority = %d, want 5", job.Priority)
	}

	repo.mu.Lock()
	createCalls := repo.createCalls
	created := len(repo.created)
	repo.mu.Unlock()
	workers.mu.Lock()
	startCalls := workers.startCalls
	workers.mu.Unlock()

	if createCalls != 1 || created != 1 {
		t.Fatalf("repo.Create calls = %d/%d, want 1/1", createCalls, created)
	}
	if startCalls != 1 {
		t.Fatalf("workers.Start calls = %d, want 1", startCalls)
	}
}

func TestJobServiceCreateJobErrors(t *testing.T) {
	errRepo := errors.New("repo failed")
	errStart := errors.New("start failed")
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		model      string
		payload    []byte
		repoErr    error
		startErr   error
		wantErr    error
		wantJobNil bool
		wantCreate int
		wantStart  int
	}{
		{name: "empty model", model: "", payload: []byte(`{}`), wantErr: domain.ErrEmptyModel, wantJobNil: true},
		{name: "invalid payload", model: "m", payload: []byte(`{`), wantErr: domain.ErrInvalidPayload, wantJobNil: true},
		{name: "repo error", model: "m", payload: []byte(`{}`), repoErr: errRepo, wantErr: errRepo, wantJobNil: true, wantCreate: 1},
		{name: "start error", model: "m", payload: []byte(`{}`), startErr: errStart, wantErr: errStart, wantCreate: 1, wantStart: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{createErr: tt.repoErr}
			workers := &mockWorkers{startErr: tt.startErr}
			svc := app.NewJobService(repo, workers, fakeClock{now: now})

			job, err := svc.CreateJob(context.Background(), tt.model, tt.payload, 0)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if (job == nil) != tt.wantJobNil {
				t.Fatalf("job nil = %v, want %v", job == nil, tt.wantJobNil)
			}

			repo.mu.Lock()
			createCalls := repo.createCalls
			repo.mu.Unlock()
			workers.mu.Lock()
			startCalls := workers.startCalls
			workers.mu.Unlock()

			if createCalls != tt.wantCreate {
				t.Fatalf("repo.Create calls = %d, want %d", createCalls, tt.wantCreate)
			}
			if startCalls != tt.wantStart {
				t.Fatalf("workers.Start calls = %d, want %d", startCalls, tt.wantStart)
			}
		})
	}
}

func TestJobServiceCreateJobContextCanceled(t *testing.T) {
	repo := &mockRepo{}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers, fakeClock{now: time.Now()})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	job, err := svc.CreateJob(ctx, "m", []byte(`{}`), 0)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if job != nil {
		t.Fatal("job must be nil")
	}

	repo.mu.Lock()
	createCalls := repo.createCalls
	repo.mu.Unlock()
	if createCalls != 0 {
		t.Fatalf("repo.Create calls = %d, want 0", createCalls)
	}
}

func TestJobServiceNilClock(t *testing.T) {
	repo := &mockRepo{}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers, nil)

	job, err := svc.CreateJob(context.Background(), "m", []byte(`{}`), 0)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if job == nil {
		t.Fatal("job is nil")
	}
}

func TestJobServiceGetJob(t *testing.T) {
	want := &domain.Job{Status: domain.StatusRunning}
	repo := &mockRepo{getJob: want}
	svc := app.NewJobService(repo, &mockWorkers{}, fakeClock{now: time.Now()})

	got, err := svc.GetJob(context.Background(), want.ID)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if got != want {
		t.Fatal("returned wrong job")
	}
}

func TestJobServiceGetJobErrors(t *testing.T) {
	errGet := errors.New("get failed")
	repo := &mockRepo{getErr: errGet}
	svc := app.NewJobService(repo, &mockWorkers{}, fakeClock{now: time.Now()})

	got, err := svc.GetJob(context.Background(), uuid.Nil())
	if !errors.Is(err, errGet) {
		t.Fatalf("error = %v, want %v", err, errGet)
	}
	if got != nil {
		t.Fatal("job must be nil")
	}
}

func TestJobServiceGetJobContextCanceled(t *testing.T) {
	repo := &mockRepo{}
	svc := app.NewJobService(repo, &mockWorkers{}, fakeClock{now: time.Now()})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	got, err := svc.GetJob(ctx, uuid.Nil())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if got != nil {
		t.Fatal("job must be nil")
	}
}

func TestJobServiceCancelJobContextCanceled(t *testing.T) {
	svc := app.NewJobService(&mockRepo{}, &mockWorkers{}, fakeClock{now: time.Now()})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	status, err := svc.CancelJob(ctx, uuid.Nil())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if status != domain.StatusFailed {
		t.Fatalf("status = %q, want failed", status)
	}
}

func TestJobServiceCancelJobErrors(t *testing.T) {
	errGet := errors.New("get failed")
	errTransition := errors.New("transition failed")
	errCancel := errors.New("cancel failed")

	tests := []struct {
		name       string
		repo       *mockRepo
		workers    *mockWorkers
		wantErr    error
		wantStatus domain.JobStatus
	}{
		{
			name:       "get error",
			repo:       &mockRepo{getErr: errGet},
			workers:    &mockWorkers{},
			wantErr:    errGet,
			wantStatus: domain.StatusFailed,
		},
		{
			name:       "transition error",
			repo:       &mockRepo{getJob: &domain.Job{Status: domain.StatusPending}, transitionErr: errTransition},
			workers:    &mockWorkers{},
			wantErr:    errTransition,
			wantStatus: domain.StatusFailed,
		},
		{
			name:       "worker cancel error",
			repo:       &mockRepo{getJob: &domain.Job{Status: domain.StatusPending}, transitionApplied: true},
			workers:    &mockWorkers{cancelErr: errCancel},
			wantErr:    errCancel,
			wantStatus: domain.StatusFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := app.NewJobService(tt.repo, tt.workers, fakeClock{now: time.Now()})
			status, err := svc.CancelJob(context.Background(), uuid.Nil())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if status != tt.wantStatus {
				t.Fatalf("status = %q, want %q", status, tt.wantStatus)
			}
		})
	}
}

func TestJobServiceCancelJobSuccess(t *testing.T) {
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	job := &domain.Job{Status: domain.StatusPending, Version: 1}
	repo := &mockRepo{getJob: job, transitionApplied: true}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers, fakeClock{now: now})

	status, err := svc.CancelJob(context.Background(), job.ID)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if status != domain.StatusCancelled {
		t.Fatalf("status = %q, want %q", status, domain.StatusCancelled)
	}
	workers.mu.Lock()
	cancelCalls := workers.cancelCalls
	workers.mu.Unlock()
	if cancelCalls != 1 {
		t.Fatalf("workers.Cancel calls = %d, want 1", cancelCalls)
	}
}
