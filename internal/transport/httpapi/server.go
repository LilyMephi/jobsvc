package httpapi

import (
	"net/http"
	"time"

	"github.com/example/jarvis/internal/config"
)

type ServerOptions struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
}

func ServerOptionsFromConfig(cfg config.Config) ServerOptions {
	return ServerOptions{
		Addr:              cfg.HTTPAddr,
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
		MaxHeaderBytes:    cfg.HTTPMaxHeaderBytes,
	}
}

func CreateServer(hendler *Handler, opts ServerOptions) *http.Server {
	hendler.mux.HandleFunc("GET /", hendler.homeHandler)
	hendler.mux.HandleFunc("POST /v1/jobs", hendler.createJobHandler)
	hendler.mux.HandleFunc("GET /v1/jobs/{id}", hendler.getJobsHandler)
	hendler.mux.HandleFunc("POST /v1/jobs/{id}/cancel", hendler.canceJoblHandler)
	hendler.mux.HandleFunc("GET /v1/healthz", hendler.healthHandler)
	hendler.mux.HandleFunc("GET /v1/readyz", hendler.readyHandler)

	return &http.Server{
		Addr:              opts.Addr,
		Handler:           loggingMiddleware(hendler.mux),
		ReadHeaderTimeout: opts.ReadHeaderTimeout,
		ReadTimeout:       opts.ReadTimeout,
		WriteTimeout:      opts.WriteTimeout,
		IdleTimeout:       opts.IdleTimeout,
		MaxHeaderBytes:    opts.MaxHeaderBytes,
	}
}
