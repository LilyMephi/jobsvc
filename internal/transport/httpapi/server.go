package httpapi

// // TODO: HTTP-сервер, маршрутизация и graceful shutdown.

import (
	"log"
	"net/http"
	"time"
)

func CretatServer(hendler *Handler) *http.Server {
	hendler.mux.HandleFunc("GET /", hendler.homeHandler)
	hendler.mux.HandleFunc("POST /v1/jobs", hendler.createJobHandler)
	hendler.mux.HandleFunc("GET /v1/jobs/{id}", hendler.getJobsHandler)
	hendler.mux.HandleFunc("POST /v1/jobs/{id}/cancel", hendler.canceJoblHandler)
	hendler.mux.HandleFunc("GET /v1/healthz", hendler.healthHandler)
	hendler.mux.HandleFunc("GET /ready", hendler.readyHandler)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           loggingMiddleware(hendler.mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}

	log.Println("Сервер запущен на http://localhost:8080")
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}

	return server
}
