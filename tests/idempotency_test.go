package tests

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
	"github.com/example/jarvis/internal/transport/httpapi"
)

func TestJobServiceCreateJobWithKeyIdempotent(t *testing.T) {
	repo := &mockRepo{}
	workers := &mockWorkers{}
	svc := app.NewJobService(repo, workers)

	first, created, err := svc.CreateJobWithKey(context.Background(), "m", []byte(`{"a":1}`), 5, "key-1")
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	if !created {
		t.Fatal("first create must report created=true")
	}

	second, created, err := svc.CreateJobWithKey(context.Background(), "m", []byte(`{"a":1}`), 5, "key-1")
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if created {
		t.Fatal("replay must report created=false")
	}
	if first.ID != second.ID {
		t.Fatalf("replay returned id %s, want %s", second.ID, first.ID)
	}

	repo.mu.Lock()
	createdCount := len(repo.created)
	repo.mu.Unlock()
	if createdCount != 1 {
		t.Fatalf("created rows = %d, want 1", createdCount)
	}

	third, created, err := svc.CreateJobWithKey(context.Background(), "m", []byte(`{"a":1}`), 5, "key-2")
	if err != nil {
		t.Fatalf("second key: %v", err)
	}
	if !created {
		t.Fatal("different key must create a new job")
	}
	if third.ID == first.ID {
		t.Fatal("different key reused the same job")
	}
}

func TestJobServiceCreateJobWithKeyConflict(t *testing.T) {
	svc := app.NewJobService(&mockRepo{}, &mockWorkers{})

	if _, _, err := svc.CreateJobWithKey(context.Background(), "m", []byte(`{"a":1}`), 0, "key-1"); err != nil {
		t.Fatalf("first create: %v", err)
	}

	_, _, err := svc.CreateJobWithKey(context.Background(), "m", []byte(`{"a":2}`), 0, "key-1")
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("conflicting replay error = %v, want domain.ErrConflict", err)
	}
}

func TestHTTPCreateJobIdempotency(t *testing.T) {
	repo := &mockRepo{}
	handler := newHTTPTestHandler(repo, &mockWorkers{})
	body := `{"model":"m","payload":{"file_id":"1"},"priority":5}`

	send := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body))
		req.Header.Set("Idempotency-Key", "key-1")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	first := send()
	if first.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want 201", first.Code)
	}

	second := send()
	if second.Code != http.StatusOK {
		t.Fatalf("replay status = %d, want 200", second.Code)
	}
	if got := second.Header().Get("Idempotency-Replayed"); got != "true" {
		t.Fatalf("Idempotency-Replayed = %q, want true", got)
	}

	repo.mu.Lock()
	createdCount := len(repo.created)
	repo.mu.Unlock()
	if createdCount != 1 {
		t.Fatalf("created rows = %d, want 1", createdCount)
	}
}

func TestHTTPCreateJobIdempotencyConflict(t *testing.T) {
	handler := newHTTPTestHandler(&mockRepo{}, &mockWorkers{})

	send := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body))
		req.Header.Set("Idempotency-Key", "key-1")
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}

	if rr := send(`{"model":"m","payload":{"a":1},"priority":0}`); rr.Code != http.StatusCreated {
		t.Fatalf("first status = %d, want 201", rr.Code)
	}

	rr := send(`{"model":"m","payload":{"a":2},"priority":0}`)
	if rr.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d, want 409", rr.Code)
	}
	if got := decodeHTTPError(t, rr.Body.Bytes()).Error.Code; got != string(httpapi.CodeConflict) {
		t.Fatalf("code = %q, want %q", got, httpapi.CodeConflict)
	}
}

func TestHTTPCreateJobIdempotencyKeyTooLong(t *testing.T) {
	body := `{"model":"m","payload":{},"priority":0}`
	req := httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body))
	req.Header.Set("Idempotency-Key", strings.Repeat("x", 256))
	rr := httptest.NewRecorder()

	newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rr.Code)
	}
}
