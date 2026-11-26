package worker

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
	"uuid"
)

var (
	ErrShutdown   = errors.New("worker: manager is shut down")
	ErrStartAgain = errors.New("worker: job is already running")
)

type Worker struct {
	ID      uuid.UUID
	Payload []byte
	ctx     context.Context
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
	workDelay   time.Duration
}

type Option func(*WorkerManager)

func WithWorkDelay(d time.Duration) Option {
	return func(wm *WorkerManager) { wm.workDelay = d }
}

func NewWorkerManager(maxWorkers int, opts ...Option) *WorkerManager {
	if maxWorkers <= 0 {
		maxWorkers = runtime.GOMAXPROCS(0)
	}

	ctx, cancel := context.WithCancel(context.Background())
	wm := &WorkerManager{
		ctx:         ctx,
		cancel:      cancel,
		wg:          sync.WaitGroup{},
		workers:     make(chan struct{}, maxWorkers),
		cancelworks: make(map[uuid.UUID]context.CancelFunc),
		closed:      false,
		done:        make(chan struct{}),
		workDelay:   time.Second,
	}
	for _, opt := range opts {
		opt(wm)
	}
	return wm
}

func (wm *WorkerManager) Start(ctx context.Context, id uuid.UUID, payload []byte) error {
	wm.mtx.Lock()
	select {
	case <-wm.ctx.Done():
		wm.mtx.Unlock()
		return ErrShutdown
	default:
	}

	if wm.closed {
		wm.mtx.Unlock()
		return ErrShutdown
	}

	if _, ok := wm.cancelworks[id]; ok {
		wm.mtx.Unlock()
		return ErrStartAgain
	}

	w_ctx, cancel := context.WithCancel(wm.ctx)
	wm.cancelworks[id] = cancel
	wm.wg.Add(1)
	wm.mtx.Unlock()

	worker := Worker{
		ID:      id,
		ctx:     w_ctx,
		Payload: payload,
	}

	select {
	case <-w_ctx.Done():
		defer wm.wg.Done()
		defer func() {
			wm.mtx.Lock()
			cancel()
			delete(wm.cancelworks, id)
			wm.mtx.Unlock()
		}()
		if wm.ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrShutdown
	case wm.workers <- struct{}{}:
		go func() {
			defer wm.wg.Done()
			defer func() { <-wm.workers }()
			defer func() {
				wm.mtx.Lock()
				cancel()
				delete(wm.cancelworks, id)
				wm.mtx.Unlock()
			}()
			wm.dowork(worker)
		}()
	}
	return nil
}

func (wm *WorkerManager) dowork(work Worker) {
	defer func() {
		rec := recover()

		if rec != nil {
			log.Printf("Panic recover: %v\n%s", rec, debug.Stack())
		}

	}()
	log.Printf("worker: job %s started", work.ID)
	defer log.Printf("worker: job %s stopped", work.ID)

	delay := wm.workDelay
	if delay <= 0 {
		delay = time.Second
	}

	select {
	case <-work.ctx.Done():
		log.Printf("worker: job %s cancelled", work.ID)
		return
	case <-time.After(delay):
		log.Printf("worker: job %s done, payload=%s", work.ID, work.Payload)
	}
}

func (wm *WorkerManager) Cancel(ctx context.Context, id uuid.UUID) error {
	wm.mtx.Lock()
	cancel, ok := wm.cancelworks[id]
	wm.mtx.Unlock()

	if ok {
		cancel()
		return nil
	}

	return nil
}

func (wm *WorkerManager) Shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	wm.mtx.Lock()

	if !wm.closed {
		mCancel := wm.cancel
		mCancel()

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
