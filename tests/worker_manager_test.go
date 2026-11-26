package tests

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/worker"
)

func waitJobCleaned(t *testing.T, wm *worker.WorkerManager, id uuid.UUID) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		err := wm.Start(context.Background(), id, nil)
		if err == nil {
			_ = wm.Cancel(context.Background(), id)
			return
		}
		if !errors.Is(err, worker.ErrStartAgain) {
			t.Fatalf("unexpected error while waiting for cleanup: %v", err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("job was not cleaned up")
}

func TestWorkerManagerStartCompletes(t *testing.T) {
	wm := worker.NewWorkerManager(2, worker.WithWorkDelay(10*time.Millisecond))
	id := uuid.New()

	if err := wm.Start(context.Background(), id, []byte(`{"x":1}`)); err != nil {
		t.Fatalf("start: %v", err)
	}

	waitJobCleaned(t, wm, id)

	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestWorkerManagerStartDuplicate(t *testing.T) {
	wm := worker.NewWorkerManager(2, worker.WithWorkDelay(50*time.Millisecond))
	ctx := context.Background()
	id := uuid.New()

	if err := wm.Start(ctx, id, nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := wm.Start(ctx, id, nil); !errors.Is(err, worker.ErrStartAgain) {
		t.Fatalf("second start error = %v, want ErrStartAgain", err)
	}

	if err := wm.Cancel(ctx, id); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestWorkerManagerStartAfterShutdown(t *testing.T) {
	wm := worker.NewWorkerManager(1)
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	if err := wm.Start(context.Background(), uuid.New(), nil); !errors.Is(err, worker.ErrShutdown) {
		t.Fatalf("start after shutdown error = %v, want ErrShutdown", err)
	}
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("second shutdown: %v", err)
	}
}

func TestWorkerManagerCancelUnknownAndIdempotent(t *testing.T) {
	wm := worker.NewWorkerManager(1, worker.WithWorkDelay(100*time.Millisecond))
	ctx := context.Background()

	if err := wm.Cancel(ctx, uuid.New()); err != nil {
		t.Fatalf("cancel unknown: %v", err)
	}

	id := uuid.New()
	if err := wm.Start(ctx, id, nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := wm.Cancel(ctx, id); err != nil {
		t.Fatalf("first cancel: %v", err)
	}
	if err := wm.Cancel(ctx, id); err != nil {
		t.Fatalf("second cancel: %v", err)
	}

	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestWorkerManagerConcurrencyLimit(t *testing.T) {
	wm := worker.NewWorkerManager(1, worker.WithWorkDelay(200*time.Millisecond))
	ctx := context.Background()
	id1 := uuid.New()
	id2 := uuid.New()

	if err := wm.Start(ctx, id1, nil); err != nil {
		t.Fatalf("first start: %v", err)
	}

	second := make(chan error, 1)
	go func() { second <- wm.Start(ctx, id2, nil) }()

	select {
	case err := <-second:
		t.Fatalf("second start did not wait for a free slot: %v", err)
	case <-time.After(30 * time.Millisecond):
	}

	if err := wm.Cancel(ctx, id1); err != nil {
		t.Fatalf("cancel first: %v", err)
	}

	select {
	case err := <-second:
		if err != nil {
			t.Fatalf("second start: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("second start still blocked after slot release")
	}

	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestWorkerManagerCancelWhileWaitingForSlot(t *testing.T) {
	wm := worker.NewWorkerManager(1, worker.WithWorkDelay(500*time.Millisecond))
	ctx := context.Background()
	id1 := uuid.New()
	id2 := uuid.New()

	if err := wm.Start(ctx, id1, nil); err != nil {
		t.Fatalf("first start: %v", err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- wm.Start(ctx, id2, nil) }()

	done := false
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		_ = wm.Cancel(ctx, id2)
		select {
		case err := <-errCh:
			if err == nil {
				t.Fatal("start must fail when cancelled while waiting for a slot")
			}
			done = true
		case <-time.After(10 * time.Millisecond):
		}
		if done {
			break
		}
	}
	if !done {
		t.Fatal("start still blocked after cancel")
	}

	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestWorkerManagerShutdownCancelsAndWaits(t *testing.T) {
	wm := worker.NewWorkerManager(2, worker.WithWorkDelay(500*time.Millisecond))
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if err := wm.Start(ctx, uuid.New(), nil); err != nil {
			t.Fatalf("start %d: %v", i, err)
		}
	}

	start := time.Now()
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 300*time.Millisecond {
		t.Fatalf("shutdown waited for natural completion: %v", elapsed)
	}

	if err := wm.Start(ctx, uuid.New(), nil); !errors.Is(err, worker.ErrShutdown) {
		t.Fatalf("start after shutdown error = %v, want ErrShutdown", err)
	}
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("second shutdown: %v", err)
	}
}

func TestWorkerManagerDefaultConcurrency(t *testing.T) {
	wm := worker.NewWorkerManager(0)
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}

func TestWorkerManagerDefaultWorkDelay(t *testing.T) {
	wm := worker.NewWorkerManager(1, worker.WithWorkDelay(0))
	ctx := context.Background()
	id := uuid.New()

	if err := wm.Start(ctx, id, nil); err != nil {
		t.Fatalf("start: %v", err)
	}
	if err := wm.Cancel(ctx, id); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if err := wm.Shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
