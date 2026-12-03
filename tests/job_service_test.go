package tests

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
)

type mockRepo struct {
	mu            sync.Mutex
	pingErr       error
	dbTime        time.Time
	createCalls   int
	createErr     error
	created       []*domain.Job
	byKey         map[string]*domain.Job
	getCalls      int
	getJob        *domain.Job
	getJobs       []*domain.Job
	getErr        error
	getFn         func(call int) (*domain.Job, error)
	cancelCalls   int
	cancelStatus  domain.JobStatus
	cancelApplied bool
	cancelErr     error
}

func (r *mockRepo) Ping(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.pingErr
}

func (r *mockRepo) Create(_ context.Context, job *domain.Job) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.createCalls++
	if !r.dbTime.IsZero() {
		job.CreatedAt = r.dbTime
		job.UpdatedAt = r.dbTime
	}
	r.created = append(r.created, job)
	return r.createErr
}

func (r *mockRepo) CreateWithIdempotency(_ context.Context, job *domain.Job, key string) (*domain.Job, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if key != "" {
		if r.byKey == nil {
			r.byKey = make(map[string]*domain.Job)
		}
		if existing, ok := r.byKey[key]; ok {
			return existing, false, nil
		}
	}

	r.createCalls++
	if !r.dbTime.IsZero() {
		job.CreatedAt = r.dbTime
		job.UpdatedAt = r.dbTime
	}
	r.created = append(r.created, job)
	if r.createErr != nil {
		return nil, false, r.createErr
	}
	if key != "" {
		r.byKey[key] = job
	}
	return job, true, nil
}

func (r *mockRepo) GetByID(_ context.Context, _ uuid.UUID) (*domain.Job, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.getCalls++
	if r.getFn != nil {
		return r.getFn(r.getCalls)
	}
	if len(r.getJobs) > 0 {
		job := r.getJobs[0]
		r.getJobs = r.getJobs[1:]
		return job, r.getErr
	}
	return r.getJob, r.getErr
}

func (r *mockRepo) Cancel(_ context.Context, _ uuid.UUID) (domain.JobStatus, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancelCalls++
	return r.cancelStatus, r.cancelApplied, r.cancelErr
}

type mockWorkers struct {
	mu            sync.Mutex
	startCalls    int
	startErr      error
	startPayloads [][]byte
	cancelCalls   int
	cancelErr     error
	shutdownCalls int
	shutdownErr   error
}

func (w *mockWorkers) AddTask(_ context.Context, _ uuid.UUID, payload []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.startCalls++
	w.startPayloads = append(w.startPayloads, append([]byte(nil), payload...))
	return w.startErr
}

func (w *mockWorkers) Cancel(_ uuid.UUID) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cancelCalls++
	return true, w.cancelErr
}

func (w *mockWorkers) Shutdown(_ context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.shutdownCalls++
	return w.shutdownErr
}

func TestJobServiceCreateJobSuccess(t *testing.T) {
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	repo := &mockRepo{dbTime: now}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers)

	payload := []byte(`{"file_id":"12345"}`)
	job, err := svc.CreateJob(context.Background(), "m", payload, 5)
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
	if !job.CreatedAt.Equal(now) || !job.UpdatedAt.Equal(now) {
		t.Fatalf("timestamps = %v/%v, want %v", job.CreatedAt, job.UpdatedAt, now)
	}
	if !bytes.Equal(job.Payload, payload) {
		t.Fatalf("job payload = %q, want %q", job.Payload, payload)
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
	if len(workers.startPayloads) != 1 || !bytes.Equal(workers.startPayloads[0], payload) {
		t.Fatalf("workers.Start payload = %q, want %q", workers.startPayloads, payload)
	}
}

func TestJobServiceCreateJobErrors(t *testing.T) {
	errRepo := errors.New("repo failed")
	errStart := errors.New("start failed")

	tests := []struct {
		name       string
		model      string
		payload    []byte
		priority   int
		repoErr    error
		startErr   error
		wantErr    error
		wantJobNil bool
		wantCreate int
		wantStart  int
	}{
		{name: "empty model", model: "", payload: []byte(`{}`), wantErr: domain.ErrEmptyModel, wantJobNil: true},
		{name: "invalid payload", model: "m", payload: []byte(`{`), wantErr: domain.ErrInvalidPayload, wantJobNil: true},
		{name: "priority too low", model: "m", payload: []byte(`{}`), priority: -1, wantErr: domain.ErrInvalidPriority, wantJobNil: true},
		{name: "priority too high", model: "m", payload: []byte(`{}`), priority: 11, wantErr: domain.ErrInvalidPriority, wantJobNil: true},
		{name: "repo error", model: "m", payload: []byte(`{}`), priority: 5, repoErr: errRepo, wantErr: errRepo, wantJobNil: true, wantCreate: 1},
		{name: "start error", model: "m", payload: []byte(`{}`), priority: 5, startErr: errStart, wantErr: errStart, wantCreate: 1, wantStart: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{createErr: tt.repoErr}
			workers := &mockWorkers{startErr: tt.startErr}
			svc := app.NewJobService(repo, workers)

			job, err := svc.CreateJob(context.Background(), tt.model, tt.payload, tt.priority)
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
	svc := app.NewJobService(repo, workers)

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

func TestJobServiceGetJob(t *testing.T) {
	want := &domain.Job{Status: domain.StatusRunning}
	repo := &mockRepo{getJob: want}
	svc := app.NewJobService(repo, &mockWorkers{})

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
	svc := app.NewJobService(repo, &mockWorkers{})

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
	svc := app.NewJobService(repo, &mockWorkers{})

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
	svc := app.NewJobService(&mockRepo{}, &mockWorkers{})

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
	errCancel := errors.New("cancel failed")
	errWorker := errors.New("worker cancel failed")

	tests := []struct {
		name       string
		repo       *mockRepo
		workers    *mockWorkers
		wantErr    error
		wantStatus domain.JobStatus
	}{
		{
			name:       "repository cancel error",
			repo:       &mockRepo{cancelErr: errCancel},
			workers:    &mockWorkers{},
			wantErr:    errCancel,
			wantStatus: domain.StatusFailed,
		},
		{
			name:       "worker cancel error",
			repo:       &mockRepo{cancelStatus: domain.StatusCancelRequested, cancelApplied: true},
			workers:    &mockWorkers{cancelErr: errWorker},
			wantErr:    errWorker,
			wantStatus: domain.StatusFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := app.NewJobService(tt.repo, tt.workers)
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
	t.Run("queued moves to cancelled without worker signal", func(t *testing.T) {
		repo := &mockRepo{cancelStatus: domain.StatusCancelled, cancelApplied: true}
		workers := &mockWorkers{}
		svc := app.NewJobService(repo, workers)

		status, err := svc.CancelJob(context.Background(), uuid.Nil())
		if err != nil {
			t.Fatalf("unexpected error %v", err)
		}
		if status != domain.StatusCancelled {
			t.Fatalf("status = %q, want %q", status, domain.StatusCancelled)
		}
		workers.mu.Lock()
		cancelCalls := workers.cancelCalls
		workers.mu.Unlock()
		if cancelCalls != 0 {
			t.Fatalf("workers.Cancel calls = %d, want 0", cancelCalls)
		}
	})

	t.Run("running moves to cancel_requested and signals worker", func(t *testing.T) {
		repo := &mockRepo{cancelStatus: domain.StatusCancelRequested, cancelApplied: true}
		workers := &mockWorkers{}
		svc := app.NewJobService(repo, workers)

		status, err := svc.CancelJob(context.Background(), uuid.Nil())
		if err != nil {
			t.Fatalf("unexpected error %v", err)
		}
		if status != domain.StatusCancelRequested {
			t.Fatalf("status = %q, want %q", status, domain.StatusCancelRequested)
		}
		workers.mu.Lock()
		cancelCalls := workers.cancelCalls
		workers.mu.Unlock()
		if cancelCalls != 1 {
			t.Fatalf("workers.Cancel calls = %d, want 1", cancelCalls)
		}
	})
}

func TestJobServiceCancelJobIdempotent(t *testing.T) {
	tests := []struct {
		name       string
		status     domain.JobStatus
		wantStatus domain.JobStatus
		wantErr    error
	}{
		{name: "already cancelled", status: domain.StatusCancelled, wantStatus: domain.StatusCancelled},
		{name: "already cancel requested", status: domain.StatusCancelRequested, wantStatus: domain.StatusCancelRequested},
		{name: "succeeded is rejected", status: domain.StatusSucceeded, wantStatus: domain.StatusFailed, wantErr: app.ErrCancelFailed},
		{name: "failed is rejected", status: domain.StatusFailed, wantStatus: domain.StatusFailed, wantErr: app.ErrCancelFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{
				cancelApplied: false,
				getJob:        &domain.Job{Status: tt.status},
			}
			workers := &mockWorkers{}
			svc := app.NewJobService(repo, workers)

			status, err := svc.CancelJob(context.Background(), uuid.Nil())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if status != tt.wantStatus {
				t.Fatalf("status = %q, want %q", status, tt.wantStatus)
			}

			repo.mu.Lock()
			cancelCalls := repo.cancelCalls
			getCalls := repo.getCalls
			repo.mu.Unlock()
			if cancelCalls != 1 {
				t.Fatalf("repo.Cancel calls = %d, want 1", cancelCalls)
			}
			if getCalls != 1 {
				t.Fatalf("repo.GetByID calls = %d, want 1", getCalls)
			}

			workers.mu.Lock()
			workerCancelCalls := workers.cancelCalls
			workers.mu.Unlock()
			if workerCancelCalls != 0 {
				t.Fatalf("workers.Cancel calls = %d, want 0", workerCancelCalls)
			}
		})
	}
}

func TestJobServiceCancelJobNotApplied(t *testing.T) {
	repo := &mockRepo{
		cancelApplied: false,
		getJob:        &domain.Job{Status: domain.StatusQueued},
	}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers)

	status, err := svc.CancelJob(context.Background(), uuid.Nil())
	if !errors.Is(err, app.ErrCancelFailed) {
		t.Fatalf("error = %v, want ErrCancelFailed", err)
	}
	if status != domain.StatusFailed {
		t.Fatalf("status = %q, want failed", status)
	}
	workers.mu.Lock()
	cancelCalls := workers.cancelCalls
	workers.mu.Unlock()
	if cancelCalls != 0 {
		t.Fatalf("workers.Cancel calls = %d, want 0", cancelCalls)
	}
}

func TestJobServiceCancelJobAfterRace(t *testing.T) {
	tests := []struct {
		name       string
		second     domain.JobStatus
		wantStatus domain.JobStatus
		wantErr    error
	}{
		{name: "race to cancelled", second: domain.StatusCancelled, wantStatus: domain.StatusCancelled},
		{name: "race to cancel requested", second: domain.StatusCancelRequested, wantStatus: domain.StatusCancelRequested},
		{name: "race to succeeded", second: domain.StatusSucceeded, wantStatus: domain.StatusFailed, wantErr: app.ErrCancelFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{
				cancelApplied: false,
				getJobs:       []*domain.Job{{Status: tt.second}},
			}
			workers := &mockWorkers{}
			svc := app.NewJobService(repo, workers)

			status, err := svc.CancelJob(context.Background(), uuid.Nil())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if status != tt.wantStatus {
				t.Fatalf("status = %q, want %q", status, tt.wantStatus)
			}

			repo.mu.Lock()
			getCalls := repo.getCalls
			cancelCalls := repo.cancelCalls
			repo.mu.Unlock()
			if getCalls != 1 {
				t.Fatalf("repo.GetByID calls = %d, want 1", getCalls)
			}
			if cancelCalls != 1 {
				t.Fatalf("repo.Cancel calls = %d, want 1", cancelCalls)
			}

			workers.mu.Lock()
			workerCancelCalls := workers.cancelCalls
			workers.mu.Unlock()
			if workerCancelCalls != 0 {
				t.Fatalf("workers.Cancel calls = %d, want 0", workerCancelCalls)
			}
		})
	}
}

func TestJobServiceCancelJobRaceReadError(t *testing.T) {
	errGet := errors.New("get failed")
	repo := &mockRepo{
		cancelApplied: false,
		getFn: func(call int) (*domain.Job, error) {
			return nil, errGet
		},
	}
	svc := app.NewJobService(repo, &mockWorkers{})

	status, err := svc.CancelJob(context.Background(), uuid.Nil())
	if !errors.Is(err, errGet) {
		t.Fatalf("error = %v, want %v", err, errGet)
	}
	if status != domain.StatusFailed {
		t.Fatalf("status = %q, want failed", status)
	}
}

func TestJobServicePing(t *testing.T) {
	errPing := errors.New("ping failed")

	t.Run("ok", func(t *testing.T) {
		svc := app.NewJobService(&mockRepo{}, &mockWorkers{})
		if err := svc.Ping(context.Background()); err != nil {
			t.Fatalf("unexpected error %v", err)
		}
	})

	t.Run("error", func(t *testing.T) {
		svc := app.NewJobService(&mockRepo{pingErr: errPing}, &mockWorkers{})
		if err := svc.Ping(context.Background()); !errors.Is(err, errPing) {
			t.Fatalf("error = %v, want %v", err, errPing)
		}
	})

	t.Run("context canceled", func(t *testing.T) {
		svc := app.NewJobService(&mockRepo{}, &mockWorkers{})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := svc.Ping(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	})
}
