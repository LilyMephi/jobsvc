package metrics

import (
	"fmt"
	"io"
	"sort"
	"sync"
)

type counter struct {
	mu     sync.Mutex
	values map[string]int64
}

func newCounter() *counter {
	return &counter{values: make(map[string]int64)}
}

func (c *counter) inc(label string) {
	c.mu.Lock()
	c.values[label]++
	c.mu.Unlock()
}

func (c *counter) snapshot() map[string]int64 {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := make(map[string]int64, len(c.values))
	for label, value := range c.values {
		out[label] = value
	}
	return out
}

var (
	transitions = newCounter()
	dbErrors    = newCounter()
)

func IncJobTransition(status string) {
	transitions.inc(status)
}

func IncDBError(op string) {
	dbErrors.inc(op)
}

// Snapshot returns copies of the current counter values.
func Snapshot() (map[string]int64, map[string]int64) {
	return transitions.snapshot(), dbErrors.snapshot()
}

func WritePrometheus(w io.Writer) {
	writeCounter(w, "job_transitions_total", "Total job state transitions.", "to", transitions.snapshot())
	writeCounter(w, "db_errors_total", "Total database errors.", "op", dbErrors.snapshot())
}

func writeCounter(w io.Writer, name, help, label string, values map[string]int64) {
	fmt.Fprintf(w, "# HELP %s %s\n", name, help)
	fmt.Fprintf(w, "# TYPE %s counter\n", name)

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		fmt.Fprintf(w, "%s{%s=%q} %d\n", name, label, key, values[key])
	}
}
