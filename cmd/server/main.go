package main

import (
	"context"
	"errors"
	"github.com/example/jarvis/internal/transport/httpapi"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// TODO: точка входа сервиса.

func main() {
	srv := httpapi.CretatServer()

	go func() {
		log.Printf("API сервер запущен на %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Ошибка запуска сервера: %v", err)
		}
	}()

	// остановка сервера по ctrl + c
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Завершение работы сервера...")

	log.Println("Завершение работы сервера...")

	// Даем активным запросам 10 секунд на завершение
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Принудительная остановка сервера: %v", err)
	}

	log.Println("Сервер успешно остановлен")
}
