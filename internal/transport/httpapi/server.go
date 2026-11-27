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
	mux.HandleFunc("GET /v1/jobs/{id}", h.getJobHandler)
	mux.HandleFunc("POST /v1/jobs/{id}/cancel", h.cancelJobHandler)
	mux.HandleFunc("GET /v1/healthz", h.healthHandler)
	mux.HandleFunc("GET /v1/readyz", h.readyHandler)
	mux.Handle("GET /metrics", defaultMetrics)
	return loggingMiddleware(recoverMiddleware(mux))
}

func CreateServer(handler http.Handler, opts ServerOptions) *http.Server {
	return &http.Server{
		Addr:              opts.Addr,
		Handler:           handler,
		ReadHeaderTimeout: opts.ReadHeaderTimeout,
		ReadTimeout:       opts.ReadTimeout,
		WriteTimeout:      opts.WriteTimeout,
		IdleTimeout:       opts.IdleTimeout,
		MaxHeaderBytes:    opts.MaxHeaderBytes,
	}
}
