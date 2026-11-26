package httpapi

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"runtime/debug"
	"time"
)

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s — %v", r.Method, r.URL.Path, time.Since(start))
	})
}

// recoverMiddleware перехватывает панику и отвечает в едином формате ошибок
// из ТЗ: {"error":{"code":"internal","message":"internal error"}}.
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("httpapi: panic: %v\n%s", rec, debug.Stack())
				writeError(w, internal(fmt.Errorf("panic: %v", rec)))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, resp any) {
	body, err := json.Marshal(resp)
	if err != nil {
		writeError(w, internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if _, err := w.Write(body); err != nil {
		log.Printf("httpapi: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	apiErr := MapError(err)
	if apiErr == nil {
		return
	}

	if apiErr.Status >= http.StatusInternalServerError {
		log.Printf("httpapi: %d %s: %v", apiErr.Status, apiErr.Code, err)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(apiErr.Status)

	resp := ErrorResponse{Error: Error{Code: string(apiErr.Code), Message: apiErr.Message}}
	if encErr := json.NewEncoder(w).Encode(resp); encErr != nil {
		log.Printf("httpapi: encode error response: %v", encErr)
	}
}
