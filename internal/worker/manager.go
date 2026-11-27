package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
	"uuid"

	"github.com/example/jarvis/internal/app"
	// "github.com/example/jarvis/internal/domain"
)

var (
	ErrShutdown   = fmt.Errorf("%w: worker manager is shut down", app.ErrWorkerUnavailable)
	ErrStartAgain = errors.New("worker: job is already running")
)

type Runner interface {
	ID() uuid.UUID
	Run(ctx context.Context) error
}

type Task struct {
	ID      uuid.UUID
	Payload []byte
	ctx     context.Context
}

func Run(ctx context.Context, id uuid.UUID, payload []byte) error {
	return nil
}

type WorkerManager struct {
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	closed      bool
	workers     chan struct{}
	mtx         sync.Mutex
	cancelworks map[uuid.UUID]context.CancelFunc
	done        chan struct{}
}

func NewWorkerManager(maxWorkers int) *WorkerManager {
	if maxWorkers <= 0 {
		maxWorkers = runtime.GOMAXPROCS(0)
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &WorkerManager{
		ctx:         ctx,
		cancel:      cancel,
		wg:          sync.WaitGroup{},
		workers:     make(chan struct{}, maxWorkers),
		cancelworks: make(map[uuid.UUID]context.CancelFunc),
		closed:      false,
		done:        make(chan struct{}),
	}
}

func (wm *WorkerManager) AddTask(ctx context.Context, id uuid.UUID, payload []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	wm.mtx.Lock()
	if wm.closed || wm.ctx.Err() != nil {
		wm.mtx.Unlock()
		return ErrShutdown
	}
	if _, ok := wm.cancelworks[id]; ok {
		wm.mtx.Unlock()
		return ErrStartAgain
	}

	wCtx, cancel := context.WithCancel(wm.ctx)
	wm.cancelworks[id] = cancel
	wm.wg.Add(1)
	wm.mtx.Unlock()

	worker := Worker{ID: id, ctx: wCtx, Payload: payload}

	select {
	case <-wm.ctx.Done():
		wm.forget(id, cancel)
		wm.wg.Done()
		return ErrShutdown
	case <-ctx.Done():
		wm.forget(id, cancel)
		wm.wg.Done()
		return ctx.Err()
	case <-wCtx.Done():
		// Cancel was called before the worker acquired a slot.
		wm.forget(id, cancel)
		wm.wg.Done()
		if wm.ctx.Err() != nil {
			return ErrShutdown
		}
		return context.Canceled
	case wm.workers <- struct{}{}:
		go func() {
			defer wm.wg.Done()
			defer func() { <-wm.workers }()
			defer wm.forget(id, cancel)
			wm.dowork(worker)
		}()
	}

	return nil
}

func (wm *WorkerManager) forget(id uuid.UUID, cancel context.CancelFunc) {
	wm.mtx.Lock()
	cancel()
	delete(wm.cancelworks, id)
	wm.mtx.Unlock()
}

func (wm *WorkerManager) dowork(work Worker) {
	defer func() {
		if rec := recover(); rec != nil {
			slog.Error("worker: panic", "job_id", work.ID, "panic", rec, "stack", string(debug.Stack()))
		}
	}()

	slog.Info("worker: job started", "job_id", work.ID)

	delay := wm.workDelay
	if delay <= 0 {
		delay = time.Second
	}

	select {
	case <-work.ctx.Done():
		slog.Info("worker: job cancelled", "job_id", work.ID)
	case <-time.After(delay):
		slog.Info("worker: job done", "job_id", work.ID)
	}
}

func (wm *WorkerManager) Cancel(ctx context.Context, id uuid.UUID) error {
	wm.mtx.Lock()
	cancel, ok := wm.cancelworks[id]
	wm.mtx.Unlock()

	if ok {
		cancel()
	}
	return nil
}

func (wm *WorkerManager) Shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	wm.mtx.Lock()
	if !wm.closed {
		wm.cancel()
		go func() {
			defer close(wm.done)
			wm.wg.Wait()
		}()
		wm.closed = true
	}
	wm.mtx.Unlock()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-wm.done:
		return nil
	}
}
