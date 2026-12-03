package tests

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
	appmetrics "github.com/example/jarvis/internal/metrics"
	"github.com/example/jarvis/internal/transport/httpapi"
)

func newHTTPTestHandler(repo *mockRepo, workers *mockWorkers) http.Handler {
	svc := app.NewJobService(repo, workers)
	return httpapi.CreateServer(httpapi.NewHandler(svc).Routes(), httpapi.ServerOptions{Addr: ":0"}).Handler
}

func decodeHTTPError(t *testing.T, body []byte) httpapi.ErrorResponse {
	t.Helper()
	var resp httpapi.ErrorResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
	return resp
}

func TestHTTPHome(t *testing.T) {
	rr := httptest.NewRecorder()
	newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	var resp httpapi.HomeResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Service == "" || len(resp.Endpoints) == 0 {
		t.Fatalf("unexpected home response: %+v", resp)
	}
}

func TestHTTPCreateJob(t *testing.T) {
	t.Run("created", func(t *testing.T) {
		repo := &mockRepo{}
		workers := &mockWorkers{}
		body := `{"model":"m","payload":{"file_id":"1"},"priority":5}`
		rr := httptest.NewRecorder()

		newHTTPTestHandler(repo, workers).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

		if rr.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201", rr.Code)
		}
		if repo.created == nil || len(workers.startPayloads) != 1 {
			t.Fatal("job not persisted or worker not started")
		}
		if string(workers.startPayloads[0]) != `{"file_id":"1"}` {
			t.Fatalf("worker payload = %s", workers.startPayloads[0])
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(`{`)))

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
		if got := decodeHTTPError(t, rr.Body.Bytes()).Error.Code; got != string(httpapi.CodeInvalidArgument) {
			t.Fatalf("code = %q, want %q", got, httpapi.CodeInvalidArgument)
		}
	})

	t.Run("invalid priority", func(t *testing.T) {
		body := `{"model":"m","payload":{},"priority":11}`
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("missing model", func(t *testing.T) {
		body := `{"payload":{},"priority":5}`
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("missing payload", func(t *testing.T) {
		body := `{"model":"m","priority":5}`
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("worker start error is unavailable", func(t *testing.T) {
		workers := &mockWorkers{startErr: errors.New("boom")}
		body := `{"model":"m","payload":{},"priority":5}`
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, workers).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rr.Code)
		}
		if got := decodeHTTPError(t, rr.Body.Bytes()).Error.Code; got != string(httpapi.CodeUnavailable) {
			t.Fatalf("code = %q, want %q", got, httpapi.CodeUnavailable)
		}
	})
}

func TestHTTPGetJob(t *testing.T) {
	id := uuid.New()

	t.Run("ok", func(t *testing.T) {
		repo := &mockRepo{getJob: &domain.Job{ID: id, Status: domain.StatusRunning}}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/jobs/"+id.String(), nil))

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		var resp httpapi.JobResponse
		if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.ID != id {
			t.Fatalf("id = %s, want %s", resp.ID, id)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/jobs/bad", nil))

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})

	t.Run("not found", func(t *testing.T) {
		repo := &mockRepo{getErr: domain.ErrNotFound}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/jobs/"+id.String(), nil))

		if rr.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rr.Code)
		}
	})
}

func TestHTTPCancelJob(t *testing.T) {
	id := uuid.New()
	path := "/v1/jobs/" + id.String() + "/cancel"

	t.Run("running accepted", func(t *testing.T) {
		repo := &mockRepo{cancelStatus: domain.StatusCancelRequested, cancelApplied: true}
		workers := &mockWorkers{}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, workers).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))

		if rr.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want 202", rr.Code)
		}
		if workers.cancelCalls != 1 {
			t.Fatalf("worker cancel calls = %d, want 1", workers.cancelCalls)
		}
	})

	t.Run("already cancel requested", func(t *testing.T) {
		repo := &mockRepo{getJob: &domain.Job{ID: id, Status: domain.StatusCancelRequested}}
		workers := &mockWorkers{}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, workers).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))

		if rr.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want 202", rr.Code)
		}
		if workers.cancelCalls != 0 {
			t.Fatalf("worker cancel calls = %d, want 0", workers.cancelCalls)
		}
	})

	t.Run("pending ok", func(t *testing.T) {
		repo := &mockRepo{cancelStatus: domain.StatusCancelled, cancelApplied: true}
		workers := &mockWorkers{}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, workers).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
		if workers.cancelCalls != 0 {
			t.Fatalf("worker cancel calls = %d, want 0", workers.cancelCalls)
		}
	})

	t.Run("already cancelled", func(t *testing.T) {
		repo := &mockRepo{getJob: &domain.Job{ID: id, Status: domain.StatusCancelled}}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
	})

	t.Run("terminal conflict", func(t *testing.T) {
		repo := &mockRepo{getJob: &domain.Job{ID: id, Status: domain.StatusSucceeded}}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))

		if rr.Code != http.StatusConflict {
			t.Fatalf("status = %d, want 409", rr.Code)
		}
		if got := decodeHTTPError(t, rr.Body.Bytes()).Error.Code; got != string(httpapi.CodeConflict) {
			t.Fatalf("code = %q, want %q", got, httpapi.CodeConflict)
		}
	})

	t.Run("worker cancel error is internal", func(t *testing.T) {
		repo := &mockRepo{cancelStatus: domain.StatusCancelRequested, cancelApplied: true}
		workers := &mockWorkers{cancelErr: errors.New("cancel failed")}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, workers).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, path, nil))

		if rr.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rr.Code)
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs/bad/cancel", nil))

		if rr.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rr.Code)
		}
	})
}

func TestHTTPCreateJobBodyLimit(t *testing.T) {
	body := `{"model":"m","payload":"` + strings.Repeat("a", 1<<20) + `"}`
	rr := httptest.NewRecorder()

	newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).
		ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/v1/jobs", strings.NewReader(body)))

	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rr.Code)
	}
}

func TestHTTPMetrics(t *testing.T) {
	appmetrics.IncJobTransition("running")

	rr := httptest.NewRecorder()
	newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).
		ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rr.Code)
	}
	body := rr.Body.String()
	if !strings.Contains(body, "jobs_created_total") {
		t.Fatalf("metrics body does not contain jobs_created_total:\n%s", body)
	}
	if !strings.Contains(body, "http_requests_total") {
		t.Fatalf("metrics body does not contain http_requests_total:\n%s", body)
	}
	if !strings.Contains(body, `job_transitions_total{to="running"}`) {
		t.Fatalf("metrics body does not contain job_transitions_total{to=\"running\"}:\n%s", body)
	}
}

func TestHTTPHealthAndReady(t *testing.T) {
	t.Run("health", func(t *testing.T) {
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/healthz", nil))

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
	})

	t.Run("ready ok", func(t *testing.T) {
		rr := httptest.NewRecorder()
		newHTTPTestHandler(&mockRepo{}, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/readyz", nil))

		if rr.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rr.Code)
		}
	})

	t.Run("ready unavailable", func(t *testing.T) {
		repo := &mockRepo{pingErr: errors.New("db down")}
		rr := httptest.NewRecorder()
		newHTTPTestHandler(repo, &mockWorkers{}).ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/v1/readyz", nil))

		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503", rr.Code)
		}
		if got := decodeHTTPError(t, rr.Body.Bytes()).Error.Code; got != string(httpapi.CodeUnavailable) {
			t.Fatalf("code = %q, want %q", got, httpapi.CodeUnavailable)
		}
	})
}
