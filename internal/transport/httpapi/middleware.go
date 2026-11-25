package httpapi

import (
	"encoding/json"
	"github.com/example/jarvis/internal/domain"
	"log"
	"net/http"
	"time"
	"uuid"
)

// TODO: middleware (recover, логирование, метрики).
func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s — %v", r.Method, r.URL.Path, time.Since(start))
	})
}

func writeJSON(w http.ResponseWriter, code int, Id uuid.UUID, Sts domain.JobStatus, Err *string, StartedAt time.Time, FinishedAt *time.Time) []byte {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)

	resp := JobResponse{
		ID:         uuid.New(),
		Status:     "completed",
		Error:      Err,
		StartedAt:  StartedAt,
		FinishedAt: FinishedAt,
	}

	jsn, err := json.Marshal(resp)
	if err != nil {
		log.Printf("Ошибка кодирования JSON: %v", err)
	}

	return jsn
}
