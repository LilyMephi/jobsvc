package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
)

const (
	maxBodyBytes         = 1 << 20
	maxIdempotencyKeyLen = 255
)

type Handler struct {
	service *app.JobService
}

func NewHandler(service *app.JobService) *Handler {
	return &Handler{service: service}
}

func (h *Handler) homeHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, HomeResponse{
		Service: "job-service",
		Version: "v1",
		Endpoints: map[string]string{
			"GET /":                     "API description and endpoint list",
			"POST /v1/jobs":             `create a job; body: {"model":"...","payload":{...},"priority":0..10}`,
			"GET /v1/jobs/{id}":         "get a job by UUID",
			"POST /v1/jobs/{id}/cancel": "cancel: pending/queued -> 200, running -> 202, terminal -> 409",
			"GET /v1/healthz":           "liveness: process is alive",
			"GET /v1/readyz":            "readiness: database is reachable",
			"GET /metrics":              "Prometheus metrics",
		},
	})
}

func (h *Handler) createJobHandler(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var req CreateJobRequest
	if err := dec.Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, requestTooLarge("request body is too large", err))
			return
		}
		writeError(w, invalidArgument("invalid JSON body", err))
		return
	}

	var extra json.RawMessage
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, invalidArgument("invalid JSON body: unexpected trailing data", nil))
		return
	}

	if err := req.Validate(); err != nil {
		writeError(w, err)
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(idempotencyKey) > maxIdempotencyKeyLen {
		writeError(w, invalidArgument("Idempotency-Key is too long", nil))
		return
	}

	job, created, err := h.service.CreateJobWithKey(
		r.Context(), req.Model, []byte(req.Payload), req.Priority, idempotencyKey,
	)
	if err != nil {
		writeError(w, err)
		return
	}

	if !created {
		w.Header().Set("Idempotency-Replayed", "true")
		writeJSON(w, http.StatusOK, newJobResponse(job))
		return
	}

	defaultMetrics.incCreated()
	writeJSON(w, http.StatusCreated, newJobResponse(job))
}

func (h *Handler) getJobHandler(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, invalidArgument("invalid job id", err))
		return
	}

	job, err := h.service.GetJob(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, newJobResponse(job))
}

func (h *Handler) cancelJobHandler(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, invalidArgument("invalid job id", err))
		return
	}

	status, err := h.service.CancelJob(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}

	code := http.StatusOK
	if status == domain.StatusCancelRequested {
		code = http.StatusAccepted
	}

	writeJSON(w, code, JobCancelResponse{ID: id, Status: status})
}

func (h *Handler) healthHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}

func (h *Handler) readyHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.service.Ping(ctx); err != nil {
		writeError(w, unavailable("database is unavailable", err))
		return
	}

	writeJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}

func newJobResponse(job *domain.Job) JobResponse {
	return JobResponse{
		ID:           job.ID,
		Status:       job.Status,
		AttemptCount: job.AttemptCount,
		CreatedAt:    job.CreatedAt,
		UpdatedAt:    job.UpdatedAt,
		StartedAt:    job.StartedAt,
		FinishedAt:   job.FinishedAt,
		Error:        job.ErrorMessage,
	}
}
