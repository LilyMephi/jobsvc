package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
)

type Handler struct {
	service *app.JobService
	mux     *http.ServeMux
}

func NewHandler(srvs *app.JobService) *Handler {

	return &Handler{service: srvs, mux: http.NewServeMux()} //#TODO
}

func (handler *Handler) homeHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, HomeResponse{
		Service: "job-service",
		Version: "v1",
		Endpoints: map[string]string{
			"GET /":                     "описание API и список методов",
			"POST /v1/jobs":             `создать задачу; body: {"model":"...","payload":{...},"priority":0..10}`,
			"GET /v1/jobs/{id}":         "получить статус задачи по UUID",
			"POST /v1/jobs/{id}/cancel": "отменить задачу: pending/queued → 200, running → 202, терминальные → 409",
			"GET /v1/healthz":           "liveness: процесс жив",
			"GET /v1/readyz":            "readiness: проверка доступности БД",
		},
	})
}

func (handler *Handler) createJobHandler(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()

	var req CreateJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, invalidArgument("invalid JSON body", err))
		return
	}

	if err := req.Validate(); err != nil {
		writeError(w, err)
		return
	}

	job, err := handler.service.CreateJob(r.Context(), req.Model, []byte(req.Payload), req.Priority)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, JobResponse{
		ID:         job.ID,
		Status:     job.Status,
		Error:      job.ErrorMessage,
		CreatedAt:  job.CreatedAt,
		FinishedAt: job.FinishedAt,
	})
}

func (handler *Handler) getJobsHandler(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, invalidArgument("invalid job id", err))
		return
	}

	job, err := handler.service.GetJob(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, JobResponse{
		ID:         job.ID,
		Status:     job.Status,
		Error:      job.ErrorMessage,
		CreatedAt:  job.CreatedAt,
		FinishedAt: job.FinishedAt,
	})
}

func (handler *Handler) canceJoblHandler(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, invalidArgument("invalid job id", err))
		return
	}

	status, err := handler.service.CancelJob(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}

	code := http.StatusOK
	if status == domain.StatusCancelRequested {
		code = http.StatusAccepted
	}

	writeJSON(w, code, JobCancelResponse{
		ID:     id,
		Status: status,
	})
}

func (handler *Handler) healthHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}

func (handler *Handler) readyHandler(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := handler.service.Ping(ctx); err != nil {
		writeError(w, unavailable("database is unavailable", err))
		return
	}

	writeJSON(w, http.StatusOK, HealthResponse{Status: "ok"})
}
