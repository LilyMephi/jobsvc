package tests

import (
	"context"
	"errors"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
	"github.com/example/jarvis/internal/transport/httpapi"
	"github.com/example/jarvis/internal/worker"
)

type panicRepo struct{}

func (panicRepo) Ping(context.Context) error { panic("ping panic") }

func (panicRepo) Create(context.Context, *domain.Job) error { panic("create panic") }

func (panicRepo) GetByID(context.Context, uuid.UUID) (*domain.Job, error) {
	panic("get panic")
}

func (panicRepo) Cancel(context.Context, uuid.UUID) (domain.JobStatus, bool, error) {
	panic("cancel panic")
}

type lostSignalWorkers struct {
	cancelCalls int
}

func (w *lostSignalWorkers) AddTask(context.Context, uuid.UUID, []byte) error {
	return nil
}

func (w *lostSignalWorkers) Cancel(uuid.UUID) (bool, error) {
	w.cancelCalls++
	return false, nil
}

func (w *lostSignalWorkers) Shutdown(context.Context) error {
	return nil
}

func TestRegressionCreateJobStartsPending(t *testing.T) {
	svc := app.NewJobService(&mockRepo{}, &mockWorkers{})

	job, err := svc.CreateJob(context.Background(), "m", []byte(`{}`), 0)
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if job.Status != domain.StatusPending {
		t.Fatalf("created job status = %q, want pending", job.Status)
	}
}

func TestRegressionCreateJobAddTaskErrorMapsToUnavailable(t *testing.T) {
	workers := &mockWorkers{startErr: worker.ErrQueueFull}
	svc := app.NewJobService(&mockRepo{}, workers)

	job, err := svc.CreateJob(context.Background(), "m", []byte(`{}`), 0)
	if err == nil {
		t.Fatal("CreateJob must fail when AddTask fails")
	}
	if !errors.Is(err, app.ErrWorkerUnavailable) {
		t.Fatalf("CreateJob error = %v, want app.ErrWorkerUnavailable", err)
	}
	if job == nil {
		t.Fatal("job must be returned after the row was committed")
	}
}

func TestRegressionMapErrorContextCanceled(t *testing.T) {
	got := httpapi.MapError(context.Canceled)
	if got == nil {
		t.Fatal("MapError(context.Canceled) returned nil")
	}
	if got.Status != 499 {
		t.Fatalf("MapError(context.Canceled).Status = %d, want 499", got.Status)
	}
}

func TestRegressionMapErrorWorkerErrors(t *testing.T) {
	for _, err := range []error{
		worker.ErrQueueFull,
		worker.ErrManagerClosed,
		worker.ErrShutdown,
	} {
		got := httpapi.MapError(err)
		if got == nil {
			t.Fatalf("MapError(%v) returned nil", err)
		}
		if got.Status != http.StatusServiceUnavailable {
			t.Errorf("MapError(%v).Status = %d, want 503", err, got.Status)
		}
	}
}

func TestRegressionNewWorkerManagerDoesNotReturnNil(t *testing.T) {
	wm := worker.NewWorkerManager(1)
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil without an error")
	}
}

func TestRegressionNewJobCopiesPayload(t *testing.T) {
	payload := []byte(`{"a":1}`)
	job, err := domain.NewJob("m", payload, 0)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}

	payload[0] = '['
	if string(job.Payload) != `{"a":1}` {
		t.Fatalf("NewJob shares payload slice: %q", job.Payload)
	}
}

func TestRegressionTransportDoesNotImportPGX(t *testing.T) {
	files, err := filepath.Glob("../internal/transport/httpapi/*.go")
	if err != nil {
		t.Fatalf("glob transport files: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("transport files not found")
	}

	fset := token.NewFileSet()
	for _, name := range files {
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", name, err)
			}
			if strings.HasPrefix(path, "github.com/jackc/pgx") {
				t.Errorf("%s imports adapter dependency %q", name, path)
			}
		}
	}
}

func TestRegressionMigrationReleasesAdvisoryLockSafely(t *testing.T) {
	data, err := os.ReadFile("../internal/adapter/postgres/migrate.go")
	if err != nil {
		t.Fatalf("read migrate.go: %v", err)
	}
	src := string(data)

	if !strings.Contains(src, "pg_advisory_lock(") {
		t.Error("migrate.go must acquire a session-level advisory lock")
	}
	if !strings.Contains(src, "pg_advisory_unlock(") {
		t.Error("migrate.go must explicitly release the advisory lock")
	}
	if !strings.Contains(src, "!unlocked") {
		t.Error("migrate.go must check the pg_advisory_unlock result")
	}
	if !strings.Contains(src, "conn.Conn().Close") {
		t.Error("migrate.go must close the physical connection when unlock fails")
	}
}

func TestRegressionWorkerDoesNotUseFmtPrintfWithPayload(t *testing.T) {
	data, err := os.ReadFile("../internal/worker/manager.go")
	if err != nil {
		t.Fatalf("read manager.go: %v", err)
	}
	src := string(data)

	if strings.Contains(src, "fmt.Printf") {
		t.Error("manager.go still logs through fmt.Printf")
	}
	if strings.Contains(src, "task.payload") && strings.Contains(src, "Printf") {
		t.Error("manager.go still prints task payload")
	}
}

func TestRegressionWorkerErrorsUseLowercase(t *testing.T) {
	errorsList := map[string]error{
		"ErrShutdown":      worker.ErrShutdown,
		"ErrStartAgain":    worker.ErrStartAgain,
		"ErrManagerClosed": worker.ErrManagerClosed,
		"ErrQueueFull":     worker.ErrQueueFull,
	}

	for name, err := range errorsList {
		r, _ := utf8.DecodeRuneInString(err.Error())
		if unicode.IsUpper(r) {
			t.Errorf("%s = %q must start with a lowercase letter", name, err)
		}
	}
}

func TestRegressionHTTPRejectsTrailingJSON(t *testing.T) {
	body := `{"model":"m","payload":{}}{"extra":true}`
	rr := httptest.NewRecorder()

	newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).
		ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for trailing JSON", rr.Code)
	}
}

func TestRegressionHTTPRejectsUnknownFields(t *testing.T) {
	body := `{"model":"m","payload":{},"unknown":true}`
	rr := httptest.NewRecorder()

	newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).
		ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for unknown field", rr.Code)
	}
}

func TestRegressionHTTPBodyTooLargeReturns413(t *testing.T) {
	body := `{"model":"m","payload":"` + strings.Repeat("a", 1<<20) + `"}`
	rr := httptest.NewRecorder()

	newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).
		ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rr.Code)
	}
}

func TestRegressionRecoverMiddlewareReturnsJSON500(t *testing.T) {
	svc := app.NewJobService(panicRepo{}, &mockWorkers{})
	handler := httpapi.CreateServer(
		httpapi.NewHandler(svc).Routes(),
		httpapi.ServerOptions{Addr: ":0"},
	).Handler

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/readyz", nil))

	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rr.Code)
	}
	body := rr.Body.String()
	if strings.Contains(body, "panic") || strings.Contains(body, "goroutine") {
		t.Fatalf("response leaks panic details: %q", body)
	}
}

func TestRegressionCancelLostSignalIsIdempotent(t *testing.T) {
	repo := &mockRepo{
		cancelStatus:  domain.StatusCancelRequested,
		cancelApplied: true,
	}
	workers := &lostSignalWorkers{}
	svc := app.NewJobService(repo, workers)

	status, err := svc.CancelJob(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("CancelJob: %v", err)
	}
	if status != domain.StatusCancelRequested {
		t.Fatalf("status = %q, want cancel_requested", status)
	}
	if workers.cancelCalls != 1 {
		t.Fatalf("worker cancel calls = %d, want 1", workers.cancelCalls)
	}
}

func TestRegressionRunWorkIsIdempotent(t *testing.T) {
	progress := newFakeJobProgress()
	wm := worker.NewWorkerManager(1, worker.WithJobProgress(progress))
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil")
	}
	t.Cleanup(func() { shutdownManager(t, wm) })

	wm.RunWork()
	wm.RunWork()

	for i := 0; i < 4; i++ {
		addTask(t, wm, uuid.New())
	}
	waitFor(t, 5*time.Second, func() bool {
		return progress.snapshot().succeeded == 4
	})

	if got := progress.snapshot().maxRunning; got > 1 {
		t.Fatalf("RunWork started %d concurrent workers, want <= 1", got)
	}
}
