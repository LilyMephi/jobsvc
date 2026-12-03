package httpapi

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status != 0 {
		return
	}
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(rec, r)

		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		duration := time.Since(start)

		defaultMetrics.observe(r.Method, route, status, duration)
		slog.Info("http request",
			"method", r.Method,
			"route", route,
			"status", status,
			"duration", duration,
		)
	})
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("http panic",
					"panic", rec,
					"stack", string(debug.Stack()),
				)
				if recorder, ok := w.(*statusRecorder); ok && recorder.status != 0 {
					return
				}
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
		slog.Error("http write response failed", "error", err)
	}
}

func writeError(w http.ResponseWriter, err error) {
	apiErr := MapError(err)
	if apiErr == nil {
		return
	}

	if apiErr.Status >= http.StatusInternalServerError {
		slog.Error("http error response",
			"status", apiErr.Status,
			"code", apiErr.Code,
			"error", err,
		)
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(apiErr.Status)

	resp := ErrorResponse{Error: Error{Code: string(apiErr.Code), Message: apiErr.Message}}
	if encErr := json.NewEncoder(w).Encode(resp); encErr != nil {
		slog.Error("http encode error response failed", "error", encErr)
	}
}
