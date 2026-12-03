package tests

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/worker"
)

func newRunningManager(t *testing.T, workers int, progress *fakeJobProgress) *worker.WorkerManager {
	t.Helper()

	wm := worker.NewWorkerManager(workers, worker.WithJobProgress(progress))
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil")
	}
	wm.RunWork()
	t.Cleanup(func() { shutdownManager(t, wm) })
	return wm
}

func shutdownManager(t *testing.T, wm *worker.WorkerManager) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := wm.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func addTaskUntilAccepted(wm *worker.WorkerManager, id uuid.UUID) error {
	deadline := time.Now().Add(3 * time.Second)
	for {
		err := wm.AddTask(context.Background(), id, []byte(`{"i":1}`))
		if err == nil {
			return nil
		}
		if !errors.Is(err, worker.ErrQueueFull) {
			return err
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("queue stayed full")
		}
		time.Sleep(time.Millisecond)
	}
}

func addTask(t *testing.T, wm *worker.WorkerManager, id uuid.UUID) {
	t.Helper()
	if err := addTaskUntilAccepted(wm, id); err != nil {
		t.Fatalf("add task: %v", err)
	}
}

func countCalls(p *fakeJobProgress, kind string) int {
	n := 0
	for _, call := range p.snapshot().calls {
		if call.kind == kind {
			n++
		}
	}
	return n
}

func hasCall(p *fakeJobProgress, kind, reason string) bool {
	for _, call := range p.snapshot().calls {
		if call.kind == kind && (reason == "" || call.reason == reason) {
			return true
		}
	}
	return false
}

func TestNewWorkerManagerWithoutProgress(t *testing.T) {
	wm := worker.NewWorkerManager(1)
	if wm == nil {
		t.Fatal("NewWorkerManager must not return nil")
	}
	if err := wm.AddTask(context.Background(), uuid.New(), []byte(`{}`)); !errors.Is(err, worker.ErrNoProgress) {
		t.Fatalf("AddTask without progress = %v, want ErrNoProgress", err)
	}
	shutdownManager(t, wm)
}

func TestWorkerManagerSuccessLifecycle(t *testing.T) {
	progress := newFakeJobProgress()
	wm := newRunningManager(t, 2, progress)

	addTask(t, wm, uuid.New())

	waitFor(t, 3*time.Second, func() bool {
		return progress.snapshot().succeeded == 1
	})

	snap := progress.snapshot()
	if snap.failed != 0 {
		t.Fatalf("failed = %d, want 0", snap.failed)
	}
	if snap.maxRunning > 2 {
		t.Fatalf("maxRunning = %d, want <= 2", snap.maxRunning)
	}
	if !hasCall(progress, "running", "") || !hasCall(progress, "succeeded", "") {
		t.Fatalf("unexpected lifecycle calls: %+v", snap.calls)
	}
}

func TestWorkerManagerRunningNotAppliedDoesNotFinalize(t *testing.T) {
	progress := newFakeJobProgress()
	progress.runningApplied = false
	wm := newRunningManager(t, 1, progress)

	addTask(t, wm, uuid.New())

	waitFor(t, time.Second, func() bool {
		return countCalls(progress, "running") == 1
	})
	time.Sleep(50 * time.Millisecond)

	snap := progress.snapshot()
	if snap.succeeded != 0 || snap.failed != 0 {
		t.Fatalf("unexpected finalization: succeeded=%d failed=%d", snap.succeeded, snap.failed)
	}
}

func TestWorkerManagerAddTaskAfterShutdown(t *testing.T) {
	progress := newFakeJobProgress()
	wm := worker.NewWorkerManager(1, worker.WithJobProgress(progress))
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil")
	}

	shutdownManager(t, wm)

	err := wm.AddTask(context.Background(), uuid.New(), []byte(`{}`))
	if !errors.Is(err, worker.ErrManagerClosed) {
		t.Fatalf("AddTask after shutdown = %v, want ErrManagerClosed", err)
	}
	shutdownManager(t, wm)
}

func TestWorkerManagerAddTaskContextCanceled(t *testing.T) {
	progress := newFakeJobProgress()
	wm := worker.NewWorkerManager(1, worker.WithJobProgress(progress))
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil")
	}
	t.Cleanup(func() { shutdownManager(t, wm) })

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	id := uuid.New()
	if err := wm.AddTask(ctx, id, []byte(`{}`)); !errors.Is(err, context.Canceled) {
		t.Fatalf("AddTask error = %v, want context.Canceled", err)
	}
	if found, _ := wm.Cancel(id); found {
		t.Fatal("canceled enqueue must not leave a task in the registry")
	}
}

func TestWorkerManagerDuplicateTask(t *testing.T) {
	progress := newFakeJobProgress()
	wm := worker.NewWorkerManager(1, worker.WithJobProgress(progress))
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil")
	}
	t.Cleanup(func() { shutdownManager(t, wm) })

	id := uuid.New()
	if err := wm.AddTask(context.Background(), id, []byte(`{}`)); err != nil {
		t.Fatalf("first AddTask: %v", err)
	}
	if err := wm.AddTask(context.Background(), id, []byte(`{}`)); !errors.Is(err, worker.ErrStartAgain) {
		t.Fatalf("second AddTask = %v, want ErrStartAgain", err)
	}
}

func TestWorkerManagerQueueFullRollsBack(t *testing.T) {
	progress := newFakeJobProgress()
	wm := worker.NewWorkerManager(1, worker.WithJobProgress(progress), worker.WithQueueSize(1))
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil")
	}
	t.Cleanup(func() { shutdownManager(t, wm) })

	id1, id2 := uuid.New(), uuid.New()
	if err := wm.AddTask(context.Background(), id1, []byte(`{}`)); err != nil {
		t.Fatalf("first AddTask: %v", err)
	}
	if err := wm.AddTask(context.Background(), id2, []byte(`{}`)); !errors.Is(err, worker.ErrQueueFull) {
		t.Fatalf("second AddTask = %v, want ErrQueueFull", err)
	}
	if found, _ := wm.Cancel(id2); found {
		t.Fatal("rejected task must not remain in the registry")
	}
	if found, _ := wm.Cancel(id1); !found {
		t.Fatal("accepted queued task must be cancelable")
	}
}

func TestWorkerManagerCancelRunningAndUnknown(t *testing.T) {
	progress := newFakeJobProgress()
	wm := newRunningManager(t, 1, progress)

	if found, err := wm.Cancel(uuid.New()); found || err != nil {
		t.Fatalf("Cancel unknown = (%v, %v), want (false, nil)", found, err)
	}

	id := uuid.New()
	addTask(t, wm, id)
	waitFor(t, 2*time.Second, func() bool {
		return countCalls(progress, "running") == 1
	})

	if found, err := wm.Cancel(id); !found || err != nil {
		t.Fatalf("Cancel running = (%v, %v), want (true, nil)", found, err)
	}

	waitFor(t, 2*time.Second, func() bool {
		return hasCall(progress, "failed", "canceled")
	})

	snap := progress.snapshot()
	if snap.succeeded != 0 {
		t.Fatalf("canceled task must not succeed, succeeded=%d", snap.succeeded)
	}

	waitFor(t, 2*time.Second, func() bool {
		found, _ := wm.Cancel(id)
		return !found
	})
}

func TestWorkerManagerShutdownCancelsRunning(t *testing.T) {
	progress := newFakeJobProgress()
	wm := newRunningManager(t, 2, progress)

	for i := 0; i < 2; i++ {
		addTask(t, wm, uuid.New())
	}
	waitFor(t, 2*time.Second, func() bool {
		return countCalls(progress, "running") == 2
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	start := time.Now()
	if err := wm.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("shutdown took %v, want < 1s", elapsed)
	}

	waitFor(t, 2*time.Second, func() bool {
		snap := progress.snapshot()
		return snap.succeeded+snap.failed == 2
	})
}

func TestWorkerManagerShutdownTimeout(t *testing.T) {
	progress := newFakeJobProgress()
	gate := make(chan struct{})
	progress.runningGate = gate
	progress.runningEntered = make(chan struct{}, 1)

	wm := newRunningManager(t, 1, progress)
	addTask(t, wm, uuid.New())

	select {
	case <-progress.runningEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("MarkRunning was not entered")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := wm.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("shutdown error = %v, want DeadlineExceeded", err)
	}

	close(gate)
	waitFor(t, 2*time.Second, func() bool {
		return progress.snapshot().failed == 1
	})
	shutdownManager(t, wm)
}

func TestWorkerManagerConcurrencyLimit(t *testing.T) {
	const (
		workers = 3
		tasks   = 9
	)

	progress := newFakeJobProgress()
	wm := newRunningManager(t, workers, progress)

	for i := 0; i < tasks; i++ {
		addTask(t, wm, uuid.New())
	}
	waitFor(t, 5*time.Second, func() bool {
		return progress.snapshot().succeeded == tasks
	})

	snap := progress.snapshot()
	if snap.maxRunning > workers {
		t.Fatalf("maxRunning = %d, want <= %d", snap.maxRunning, workers)
	}
	if snap.failed != 0 {
		t.Fatalf("failed = %d, want 0", snap.failed)
	}
}

func TestWorkerManagerLoad(t *testing.T) {
	const (
		workers = 8
		tasks   = 32
	)

	progress := newFakeJobProgress()
	wm := newRunningManager(t, workers, progress)

	var wg sync.WaitGroup
	errCh := make(chan error, tasks)

	for i := 0; i < tasks; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := addTaskUntilAccepted(wm, uuid.New()); err != nil {
				errCh <- err
			}
		}()
	}

	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("add task under load: %v", err)
	}

	waitFor(t, 8*time.Second, func() bool {
		return progress.snapshot().succeeded == tasks
	})

	snap := progress.snapshot()
	if snap.maxRunning > workers {
		t.Fatalf("maxRunning = %d, want <= %d", snap.maxRunning, workers)
	}
	if snap.failed != 0 {
		t.Fatalf("failed = %d, want 0", snap.failed)
	}
}

func TestWorkerManagerShutdownUnderLoad(t *testing.T) {
	const tasks = 20

	progress := newFakeJobProgress()
	wm := newRunningManager(t, 4, progress)

	for i := 0; i < tasks; i++ {
		addTask(t, wm, uuid.New())
	}

	waitFor(t, 2*time.Second, func() bool {
		return progress.snapshot().running > 0
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := wm.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	if err := wm.AddTask(context.Background(), uuid.New(), []byte(`{}`)); !errors.Is(err, worker.ErrManagerClosed) {
		t.Fatalf("AddTask after shutdown = %v, want ErrManagerClosed", err)
	}
}
