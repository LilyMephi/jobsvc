package worker

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"
)

type regressionProgress struct{}

func (regressionProgress) MarkRunning(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}

func (regressionProgress) MarkSucceeded(context.Context, uuid.UUID) (bool, error) {
	return true, nil
}

func (regressionProgress) MarkFailed(context.Context, uuid.UUID, string) (bool, error) {
	return true, nil
}

func TestRegressionAddTaskRejectsCanceledBaseContext(t *testing.T) {
	wm := NewWorkerManager(100, WithJobProgress(regressionProgress{}))
	if wm == nil {
		t.Fatal("NewWorkerManager returned nil")
	}

	// Simulate a canceled lifecycle context without setting closed.
	wm.cancel()

	for i := 0; i < 200; i++ {
		err := wm.AddTask(context.Background(), uuid.New(), []byte(`{}`))
		if err == nil {
			t.Fatal("AddTask accepted a task after base context cancellation")
		}
		if !errors.Is(err, ErrShutdown) && !errors.Is(err, ErrManagerClosed) {
			t.Fatalf("AddTask error = %v, want ErrShutdown or ErrManagerClosed", err)
		}
	}
}

func TestRegressionAddTaskShutdownDoesNotLeakCancels(t *testing.T) {
	for iteration := 0; iteration < 100; iteration++ {
		wm := NewWorkerManager(1000, WithJobProgress(regressionProgress{}))
		if wm == nil {
			t.Fatal("NewWorkerManager returned nil")
		}

		const tasks = 50
		ids := make([]uuid.UUID, tasks)
		errs := make([]error, tasks)

		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < tasks; i++ {
			ids[i] = uuid.New()
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				errs[i] = wm.AddTask(context.Background(), ids[i], []byte(`{}`))
			}(i)
		}

		shutdownDone := make(chan error, 1)
		go func() {
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			shutdownDone <- wm.Shutdown(ctx)
		}()

		close(start)
		wg.Wait()
		if err := <-shutdownDone; err != nil {
			t.Fatalf("shutdown: %v", err)
		}

		for i, err := range errs {
			if err != nil {
				continue
			}
			if found, _ := wm.Cancel(ids[i]); found {
				t.Fatalf("accepted task %s leaked in cancels after shutdown (iteration %d)", ids[i], iteration)
			}
		}
	}
}
