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
)

var (
	ErrShutdown      = errors.New("Tasker manager is shut down")
	ErrStartAgain    = errors.New("Tasker: job is already running")
	ErrManagerClosed = errors.New("Tasker manager is closed")
	ErrQueueFull     = errors.New("max Taskers limit reached")
)

type Task struct {
	id       uuid.UUID
	payload  []byte
	ctx      context.Context
	progress JobProgress
	result   chan Result
}

type Result struct {
	err error
}

func (task *Task) Run() (err error) {
	if err := task.ctx.Err(); err != nil {
		_ = task.markFailed(task.ctx, "canceled")
		task.sendResult(Result{err: err})
		return err
	}

	ctx, cancel := context.WithTimeout(task.ctx, 5*time.Second)
	defer cancel()

	defer func() {
		if r := recover(); r != nil {
			panicMsg := fmt.Sprint(r)
			err = fmt.Errorf("panic: %s", panicMsg)
			_ = task.markFailed(ctx, panicMsg)
			task.sendResult(Result{err: err})
		}
	}()

	applied, err := task.progress.MarkRunning(task.ctx, task.id)
	if err != nil {
		_ = task.markFailed(ctx, err.Error())
		task.sendResult(Result{err: err})
		return err
	}
	if !applied {
		task.sendResult(Result{})
		return nil
	}

	fmt.Printf("[Воркер %d] взял задачу #%d (%s)\n", task.id, task.ID, task.payload)
	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
	}
	fmt.Printf("[Воркер %d] завершил работу\n", task.id)

	if err := ctx.Err(); err != nil {
		reason := "canceled"
		if errors.Is(err, context.DeadlineExceeded) {
			reason = "timeout"
		}

		if markErr := task.markFailed(ctx, reason); markErr != nil {
			task.sendResult(Result{err: markErr})
			return markErr
		}
		task.sendResult(Result{err: err})
		return err
	}

	if markErr := task.markSucceeded(ctx); markErr != nil {
		task.sendResult(Result{err: markErr})
		return markErr
	}
	task.sendResult(Result{})
	return nil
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

func (task *Task) sendResult(res Result) {
	if task.result == nil {
		return
	}
	select {
	case task.result <- res:
	default:
	}
}

func (wr *Task) ID() uuid.UUID {
	return wr.id
}

func WithJobProgress(p JobProgress) Options {
	return func(wm *WorkerManager) {
		if p != nil {
			wm.progress = p
		}
	}
}

type WorkerManager struct {
	cancel  context.CancelFunc
	baseCtx context.Context
	wg      sync.WaitGroup

	closed bool
	sem    chan Task
	mtx    sync.Mutex

	cancels      map[uuid.UUID]context.CancelFunc
	shutdownOnce sync.Once
	progress     JobProgress

	maxWorker int
}

type Options func(*WorkerManager)

func NewWorkerManager(maxTaskers int, opts ...Options) *WorkerManager {
	if maxTaskers <= 0 {
		maxTaskers = runtime.GOMAXPROCS(0)
	}

	ctx, cancel := context.WithCancel(context.Background())
	wm := &WorkerManager{
		baseCtx:   ctx,
		cancel:    cancel,
		wg:        sync.WaitGroup{},
		sem:       make(chan Task, maxTaskers),
		maxWorker: maxTaskers,
		cancels:   make(map[uuid.UUID]context.CancelFunc),
		closed:    false,
	}

	for _, opt := range opts {
		if opt != nil {
			opt(wm)
		}
	}

	if wm.progress == nil {
		return nil
	}

	return wm
}

func (wm *WorkerManager) RunWork() {
	wm.mtx.Lock()
	closed := wm.closed
	wm.mtx.Unlock()
	if closed {
		return
	}

	for w := 1; w <= wm.maxWorker; w++ {
		wm.wg.Add(1)
		go wm.worker()
	}

}

func (wm *WorkerManager) AddTask(optctx context.Context, id uuid.UUID, payload []byte) error {

	select {
	case <-optctx.Done():
		return optctx.Err()
	default:
	}

	ctx, cancel := context.WithCancel(wm.baseCtx)
	wm.mtx.Lock()
	if wm.closed {
		cancel()
		wm.mtx.Unlock()
		return ErrManagerClosed
	}

	if _, ok := wm.cancels[id]; ok {
		cancel()
		wm.mtx.Unlock()
		return ErrStartAgain
	}

	wm.cancels[id] = cancel
	wm.mtx.Unlock()

	task := Task{
		id:       id,
		payload:  payload,
		ctx:      ctx,
		progress: wm.progress,
		result:   make(chan Result, 1),
	}

	select {
	case wm.sem <- task:
		return nil
	case <-wm.baseCtx.Done():
		wm.mtx.Lock()
		delete(wm.cancels, id)
		cancel()
		wm.mtx.Unlock()
		return ErrShutdown
	case <-optctx.Done():
		wm.mtx.Lock()
		delete(wm.cancels, id)
		cancel()
		wm.mtx.Unlock()
		return optctx.Err()
	default:
		wm.mtx.Lock()
		delete(wm.cancels, id)
		cancel()
		wm.mtx.Unlock()
		return ErrQueueFull
	}

}

func (wm *WorkerManager) worker() {
	defer wm.wg.Done()

	for {
		select {
		case <-wm.baseCtx.Done():
			return
		case job := <-wm.sem:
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

	for {
		select {
		case job := <-wm.sem:
			wm.forget(job.id)
		default:
			goto wait
		}
	}

wait:
	done := make(chan struct{})
	go func() {
		wm.wg.Wait()
		close(done)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}
