package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/app"
)

var (
	ErrShutdown      = errors.New("worker manager is shut down")
	ErrStartAgain    = app.ErrTaskAlreadyQueued
	ErrManagerClosed = errors.New("worker manager is closed")
	ErrQueueFull     = errors.New("worker: queue is full")
	ErrNoProgress    = errors.New("worker: job progress store is not configured")
)

type Task struct {
	id       uuid.UUID
	payload  []byte
	ctx      context.Context
	progress JobProgress
}

func (task *Task) Run() (err error) {
	if err := task.ctx.Err(); err != nil {
		_ = task.markFailed(task.ctx, "canceled")
		return err
	}

	ctx, cancel := context.WithTimeout(task.ctx, 5*time.Second)
	defer cancel()

	defer func() {
		if r := recover(); r != nil {
			panicMsg := fmt.Sprint(r)
			err = fmt.Errorf("panic: %s", panicMsg)
			_ = task.markFailed(ctx, panicMsg)
		}
	}()

	applied, err := task.progress.MarkRunning(task.ctx, task.id)
	if err != nil {
		_ = task.markFailed(ctx, err.Error())
		return err
	}
	if !applied {
		return nil
	}

	slog.Info("worker: job started", "job_id", task.id)
	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
	}
	slog.Info("worker: job finished", "job_id", task.id)

	if err := ctx.Err(); err != nil {
		reason := "canceled"
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "timeout"
		}

		if markErr := task.markFailed(ctx, reason); markErr != nil {
			return markErr
		}
		return err
	}

	return task.markSucceeded(ctx)
}

func (task *Task) markSucceeded(ctx context.Context) error {
	dbCtx, dbCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer dbCancel()

	_, err := task.progress.MarkSucceeded(dbCtx, task.id)
	if err != nil {
		slog.Error("worker: mark succeeded", "job_id", task.id, "error", err)
	}
	return err
}

func (task *Task) markFailed(ctx context.Context, reason string) error {
	dbCtx, dbCancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer dbCancel()

	_, err := task.progress.MarkFailed(dbCtx, task.id, reason)
	if err != nil {
		slog.Error("worker: mark failed", "job_id", task.id, "reason", reason, "error", err)
	}
	return err
}

func WithJobProgress(p JobProgress) Options {
	return func(wm *WorkerManager) {
		if p != nil {
			wm.progress = p
		}
	}
}

func WithQueueSize(size int) Options {
	return func(wm *WorkerManager) {
		if size > 0 {
			wm.queueSize = size
		}
	}
}

type WorkerManager struct {
	cancel  context.CancelFunc
	baseCtx context.Context
	wg      sync.WaitGroup

	closed bool
	jobs   chan Task
	mtx    sync.Mutex

	cancels      map[uuid.UUID]context.CancelFunc
	shutdownOnce sync.Once
	startOnce    sync.Once
	progress     JobProgress

	workers   int
	queueSize int
}

type Options func(*WorkerManager)

func NewWorkerManager(numWorkers int, opts ...Options) *WorkerManager {
	if numWorkers <= 0 {
		numWorkers = runtime.GOMAXPROCS(0)
	}

	ctx, cancel := context.WithCancel(context.Background())
	wm := &WorkerManager{
		baseCtx:   ctx,
		cancel:    cancel,
		workers:   numWorkers,
		queueSize: numWorkers * 2,
		cancels:   make(map[uuid.UUID]context.CancelFunc),
	}

	for _, opt := range opts {
		if opt != nil {
			opt(wm)
		}
	}

	if wm.queueSize <= 0 {
		wm.queueSize = 1
	}
	wm.jobs = make(chan Task, wm.queueSize)

	return wm
}

func (wm *WorkerManager) RunWork() {
	wm.startOnce.Do(func() {
		wm.mtx.Lock()
		closed := wm.closed
		wm.mtx.Unlock()
		if closed {
			return
		}

		for i := 0; i < wm.workers; i++ {
			wm.wg.Add(1)
			go wm.worker()
		}
	})
}

func (wm *WorkerManager) AddTask(optctx context.Context, id uuid.UUID, payload []byte) error {
	if err := optctx.Err(); err != nil {
		return err
	}
	if wm.progress == nil {
		return ErrNoProgress
	}

	ctx, cancel := context.WithCancel(wm.baseCtx)
	task := Task{
		id:       id,
		payload:  payload,
		ctx:      ctx,
		progress: wm.progress,
	}

	wm.mtx.Lock()
	defer wm.mtx.Unlock()

	if wm.closed || wm.baseCtx.Err() != nil {
		cancel()
		return ErrManagerClosed
	}
	if err := optctx.Err(); err != nil {
		cancel()
		return err
	}
	if _, ok := wm.cancels[id]; ok {
		cancel()
		return ErrStartAgain
	}

	select {
	case wm.jobs <- task:
		wm.cancels[id] = cancel
		return nil
	default:
		cancel()
		return ErrQueueFull
	}
}

func (wm *WorkerManager) worker() {
	defer wm.wg.Done()

	for {
		select {
		case <-wm.baseCtx.Done():
			return
		case job := <-wm.jobs:
			select {
			case <-wm.baseCtx.Done():
				wm.forget(job.id)
				return
			default:
			}

			func() {
				defer wm.forget(job.id)
				job.Run()
			}()
		}
	}
}

func (wm *WorkerManager) forget(id uuid.UUID) {
	wm.mtx.Lock()
	if cancel, ok := wm.cancels[id]; ok {
		cancel()
		delete(wm.cancels, id)
	}
	wm.mtx.Unlock()
}

func (wm *WorkerManager) Cancel(id uuid.UUID) (found bool, err error) {
	wm.mtx.Lock()
	cancel, found := wm.cancels[id]
	wm.mtx.Unlock()
	if !found {
		return false, nil
	}

	cancel()
	return true, nil
}

func (wm *WorkerManager) Shutdown(ctx context.Context) error {
	wm.shutdownOnce.Do(func() {
		wm.mtx.Lock()
		wm.closed = true
		wm.mtx.Unlock()

		wm.cancel()
	})

	done := make(chan struct{})
	go func() {
		wm.wg.Wait()
		close(done)
	}()

	var err error
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case <-done:
	}

	wm.drain()
	return err
}

func (wm *WorkerManager) drain() {
	for {
		select {
		case job := <-wm.jobs:
			wm.forget(job.id)
		default:
			return
		}
	}
}
