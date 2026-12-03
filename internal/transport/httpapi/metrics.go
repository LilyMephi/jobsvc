package httpapi

import (
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"

	appmetrics "github.com/example/jarvis/internal/metrics"
)

type requestKey struct {
	method string
	route  string
	status int
}

type requestStats struct {
	count   int64
	seconds float64
}

// metrics is a tiny Prometheus-compatible registry for HTTP and job counters.
// It avoids external dependencies and keeps label cardinality bounded by using
// the matched route pattern instead of raw paths.
type metrics struct {
	mu       sync.Mutex
	requests map[requestKey]*requestStats
	created  int64
}

var defaultMetrics = &metrics{requests: make(map[requestKey]*requestStats)}

func (m *metrics) observe(method, route string, status int, duration time.Duration) {
	if route == "" {
		route = "unmatched"
	}

	m.mu.Lock()
	key := requestKey{method: method, route: route, status: status}
	stat := m.requests[key]
	if stat == nil {
		stat = &requestStats{}
		m.requests[key] = stat
	}
	stat.count++
	stat.seconds += duration.Seconds()
	m.mu.Unlock()
}

func (m *metrics) incCreated() {
	m.mu.Lock()
	m.created++
	m.mu.Unlock()
}

func (m *metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	keys := make([]requestKey, 0, len(m.requests))
	for key := range m.requests {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].method != keys[j].method {
			return keys[i].method < keys[j].method
		}
		if keys[i].route != keys[j].route {
			return keys[i].route < keys[j].route
		}
		return keys[i].status < keys[j].status
	})

	stats := make(map[requestKey]requestStats, len(m.requests))
	for key, stat := range m.requests {
		stats[key] = *stat
	}
	created := m.created
	m.mu.Unlock()

	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

	fmt.Fprintf(w, "# HELP jobs_created_total Total jobs created.\n")
	fmt.Fprintf(w, "# TYPE jobs_created_total counter\n")
	fmt.Fprintf(w, "jobs_created_total %d\n", created)

	fmt.Fprintf(w, "# HELP http_requests_total Total HTTP requests.\n")
	fmt.Fprintf(w, "# TYPE http_requests_total counter\n")
	for _, key := range keys {
		fmt.Fprintf(w, "http_requests_total{method=%q,route=%q,status=%q} %d\n",
			key.method, key.route, fmt.Sprintf("%d", key.status), stats[key].count)
	}

	fmt.Fprintf(w, "# HELP http_request_duration_seconds Total time spent in HTTP requests.\n")
	fmt.Fprintf(w, "# TYPE http_request_duration_seconds summary\n")
	for _, key := range keys {
		fmt.Fprintf(w, "http_request_duration_seconds_sum{method=%q,route=%q,status=%q} %f\n",
			key.method, key.route, fmt.Sprintf("%d", key.status), stats[key].seconds)
		fmt.Fprintf(w, "http_request_duration_seconds_count{method=%q,route=%q,status=%q} %d\n",
			key.method, key.route, fmt.Sprintf("%d", key.status), stats[key].count)
	}

	appmetrics.WritePrometheus(w)
}
