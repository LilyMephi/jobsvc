package httpapi

import (
	"net/http"
	"time"
)

type ServerOptions struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", h.homeHandler)
	mux.HandleFunc("POST /v1/jobs", h.createJobHandler)
	mux.HandleFunc("GET /v1/jobs/{id}", h.getJobsHandler)
	mux.HandleFunc("POST /v1/jobs/{id}/cancel", h.canceJoblHandler)
	mux.HandleFunc("GET /v1/healthz", h.healthHandler)
	mux.HandleFunc("GET /v1/readyz", h.readyHandler)
	return recoverMiddleware(loggingMiddleware(mux))
}

func CreateServer(hendler http.Handler, opts ServerOptions) *http.Server {
	return &http.Server{
		Addr:              opts.Addr,
		Handler:           hendler,
		ReadHeaderTimeout: opts.ReadHeaderTimeout,
		ReadTimeout:       opts.ReadTimeout,
		WriteTimeout:      opts.WriteTimeout,
		IdleTimeout:       opts.IdleTimeout,
		MaxHeaderBytes:    opts.MaxHeaderBytes,
	}
}
