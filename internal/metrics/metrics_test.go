package metrics

import (
	"bytes"
	"strings"
	"testing"
)

func TestWritePrometheus(t *testing.T) {
	transitions = newCounter()
	dbErrors = newCounter()

	IncJobTransition("running")
	IncJobTransition("running")
	IncJobTransition("cancelled")
	IncDBError("transition")
	IncDBError("transition")
	IncDBError("cancel")

	var buf bytes.Buffer
	WritePrometheus(&buf)
	got := buf.String()

	for _, want := range []string{
		"# HELP job_transitions_total Total job state transitions.",
		"# TYPE job_transitions_total counter",
		`job_transitions_total{to="cancelled"} 1`,
		`job_transitions_total{to="running"} 2`,
		"# HELP db_errors_total Total database errors.",
		"# TYPE db_errors_total counter",
		`db_errors_total{op="cancel"} 1`,
		`db_errors_total{op="transition"} 2`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("WritePrometheus() does not contain %q:\n%s", want, got)
		}
	}

	if strings.Index(got, `to="cancelled"`) > strings.Index(got, `to="running"`) {
		t.Fatalf("job transitions are not sorted:\n%s", got)
	}
}

func TestSnapshotCopiesValues(t *testing.T) {
	transitions = newCounter()
	dbErrors = newCounter()
	IncJobTransition("running")
	IncDBError("get")

	trans, dberrs := Snapshot()
	trans["running"] = 100
	dberrs["get"] = 100

	trans, dberrs = Snapshot()
	if trans["running"] != 1 {
		t.Fatalf("Snapshot leaked internal map: running = %d", trans["running"])
	}
	if dberrs["get"] != 1 {
		t.Fatalf("Snapshot leaked internal map: get = %d", dberrs["get"])
	}
}
