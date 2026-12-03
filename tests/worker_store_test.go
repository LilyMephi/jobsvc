package tests

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"
)

type progressCall struct {
	kind   string
	id     uuid.UUID
	reason string
}

type progressSnapshot struct {
	running    int
	maxRunning int
	succeeded  int
	failed     int
	calls      []progressCall
}

type fakeJobProgress struct {
	mu sync.Mutex

	calls      []progressCall
	started    map[uuid.UUID]bool
	running    int
	maxRunning int
	succeeded  int
	failed     int

	runningApplied bool
	markRunningErr error
	markSucceedErr error
	markFailedErr  error

	// runningGate blocks MarkRunning until the channel is closed.
	runningGate <-chan struct{}
	// runningEntered is signalled when MarkRunning is entered.
	runningEntered chan struct{}
}

func newFakeJobProgress() *fakeJobProgress {
	return &fakeJobProgress{
		started:        make(map[uuid.UUID]bool),
		runningApplied: true,
	}
}

func (p *fakeJobProgress) MarkRunning(_ context.Context, id uuid.UUID) (bool, error) {
	if p.runningEntered != nil {
		select {
		case p.runningEntered <- struct{}{}:
		default:
		}
	}
	if p.runningGate != nil {
		<-p.runningGate
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	p.calls = append(p.calls, progressCall{kind: "running", id: id})
	if p.markRunningErr != nil {
		return false, p.markRunningErr
	}
	if !p.runningApplied {
		return false, nil
	}

	p.started[id] = true
	p.running++
	if p.running > p.maxRunning {
		p.maxRunning = p.running
	}
	return true, nil
}

func (p *fakeJobProgress) MarkSucceeded(_ context.Context, id uuid.UUID) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.calls = append(p.calls, progressCall{kind: "succeeded", id: id})
	p.finishLocked(id)
	p.succeeded++
	return true, p.markSucceedErr
}

func (p *fakeJobProgress) MarkFailed(_ context.Context, id uuid.UUID, reason string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.calls = append(p.calls, progressCall{kind: "failed", id: id, reason: reason})
	p.finishLocked(id)
	p.failed++
	return true, p.markFailedErr
}

func (p *fakeJobProgress) finishLocked(id uuid.UUID) {
	if !p.started[id] {
		return
	}
	delete(p.started, id)
	if p.running > 0 {
		p.running--
	}
}

func (p *fakeJobProgress) snapshot() progressSnapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	return progressSnapshot{
		running:    p.running,
		maxRunning: p.maxRunning,
		succeeded:  p.succeeded,
		failed:     p.failed,
		calls:      append([]progressCall(nil), p.calls...),
	}
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}
