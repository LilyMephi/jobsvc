package httpapi

// // TODO: HTTP-сервер, маршрутизация и graceful shutdown.

import (
	"log"
	"net/http"
	"time"
)

func CretatServer() *http.Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /", homeHandler)
	mux.HandleFunc("POST /create", createHandler)
	mux.HandleFunc("GET /get", getHandler)
	mux.HandleFunc("GET /cancel", cancelHandler)
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /ready", readyHandler)

	server := &http.Server{
		Addr:              ":8080",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,  // Защита от медленных заголовков
		ReadTimeout:       10 * time.Second, // Макс. время чтения всего запроса
		WriteTimeout:      15 * time.Second, // Макс. время отправки ответа
		IdleTimeout:       60 * time.Second, // Таймаут Keep-Alive соединений
		MaxHeaderBytes:    1 << 20,          // Лимит заголовков: 1 МБ
	}

	log.Println("Сервер запущен на http://localhost:8080")
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}

	return server
}
