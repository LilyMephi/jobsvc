package tests

import (
	"context"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/domain"
	"github.com/example/jarvis/internal/worker"
)

type fakeJobStore struct {
	mu             sync.Mutex
	transitions    []domain.JobStatus
	runningApplied bool
	finishSignal   chan struct{}
}

func (s *fakeJobStore) Transition(_ context.Context, _ uuid.UUID, to domain.JobStatus, _ *string) (bool, error) {
	s.mu.Lock()
	s.transitions = append(s.transitions, to)
	applied := true
	if to == domain.StatusRunning {
		applied = s.runningApplied
	}
	s.mu.Unlock()

	if applied && to != domain.StatusRunning && s.finishSignal != nil {
		select {
		case s.finishSignal <- struct{}{}:
		default:
		}
	}

	return applied, nil
}

func (s *fakeJobStore) recorded() []domain.JobStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]domain.JobStatus(nil), s.transitions...)
}

func TestWorkerManagerStoreLifecycle(t *testing.T) {
	store := &fakeJobStore{
		runningApplied: true,
		finishSignal:   make(chan struct{}, 1),
	}
	wm := worker.NewWorkerManager(1, worker.WithWorkDelay(time.Millisecond), worker.WithJobStore(store))

	if err := wm.Start(context.Background(), uuid.New(), nil); err != nil {
		t.Fatalf("start: %v", err)
	}

	select {
	case <-store.finishSignal:
	case <-time.After(time.Second):
		t.Fatal("worker did not finish in time")
	}

	transitions := store.recorded()
	if len(transitions) != 2 {
		t.Fatalf("transitions = %v, want [running succeeded]", transitions)
	}
	if transitions[0] != domain.StatusRunning {
		t.Fatalf("first transition = %q, want running", transitions[0])
	}
	if transitions[1] != domain.StatusSucceeded {
		t.Fatalf("second transition = %q, want succeeded", transitions[1])
	}

	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestWorkerManagerSkipsJobCancelledBeforeStart(t *testing.T) {
	store := &fakeJobStore{runningApplied: false}
	wm := worker.NewWorkerManager(1, worker.WithJobStore(store), worker.WithWorkDelay(time.Second))

	if err := wm.Start(context.Background(), uuid.New(), nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	transitions := store.recorded()
	if len(transitions) != 1 || transitions[0] != domain.StatusRunning {
		t.Fatalf("transitions = %v, want only running", transitions)
	}
}
