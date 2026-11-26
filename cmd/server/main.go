package main

import (
	"context"
	"errors"
	"github.com/example/jarvis/internal/adapter/postgres"
	"github.com/example/jarvis/internal/transport/httpapi"

	"log"
	"net/http"
	// "os"
	"os/signal"
	"syscall"
	"time"
)

// TODO: точка входа сервиса.

func main() {
	// 1. Инициализация ресурсов (БД, кэш и т.д.)
	repo, err := postgres.NewRepository()
	if err != nil {
		panic("Can not connect to data base")
	}
	defer repo.Close()

	
	srv := httpapi.CretatServer() // замените на CreateServer, если в названии опечатка

	// Создаем контекст, который сам отменится при получении SIGINT или SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("API сервер запущен на %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Ошибка запуска сервера: %v", err)
		}
	}()

	// Блокируемся до получения сигнала остановки
	<-ctx.Done()
	stop() // возвращаем стандартное поведение для повторных сигналов
	log.Println("Получен сигнал завершения, останавливаем сервер...")

	// Даем 10 секунд на завершение активных запросов
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Принудительная остановка сервера: %v", err)
	}

	log.Println("Сервер успешно остановлен")
}
