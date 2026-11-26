package tests

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/example/jarvis/internal/app"
	"github.com/example/jarvis/internal/domain"
)

func TestLoadCreateJobConcurrent(t *testing.T) {
	const workers = 300

	repo := &mockRepo{}
	work := &mockWorkers{}
	svc := app.NewJobService(repo, work, fakeClock{})

	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			job, err := svc.CreateJob(context.Background(), fmt.Sprintf("model-%d", i), []byte(`{"i":1}`), i%11)
			if err != nil {
				errs <- fmt.Errorf("worker %d: %w", i, err)
				return
			}
			if job == nil {
				errs <- fmt.Errorf("worker %d: nil job", i)
			}
		}(i)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}

	repo.mu.Lock()
	createCalls := repo.createCalls
	created := len(repo.created)
	repo.mu.Unlock()
	work.mu.Lock()
	startCalls := work.startCalls
	work.mu.Unlock()

	if createCalls != workers || created != workers {
		t.Fatalf("repo.Create calls = %d/%d, want %d", createCalls, created, workers)
	}
	if startCalls != workers {
		t.Fatalf("workers.Start calls = %d, want %d", startCalls, workers)
	}
}

func TestLoadTransitionsConcurrent(t *testing.T) {
	const goroutines = 400

	var wg sync.WaitGroup
	errs := make(chan error, goroutines)

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()

			job, err := domain.NewJob("m", []byte(`{}`), 0)
			if err != nil {
				errs <- fmt.Errorf("worker %d: new job: %w", i, err)
				return
			}

			if i%2 == 0 {
				path := []domain.JobStatus{domain.StatusQueued, domain.StatusRunning, domain.StatusSucceeded}
				for _, target := range path {
					if !job.TransitionTo(target) {
						errs <- fmt.Errorf("worker %d: could not transition to %q", i, target)
						return
					}
				}
				if job.Status != domain.StatusSucceeded {
					errs <- fmt.Errorf("worker %d: status = %q, want succeeded", i, job.Status)
					return
				}
			} else {
				path := []domain.JobStatus{domain.StatusQueued, domain.StatusRunning, domain.StatusCancelRequested, domain.StatusCancelled}
				for _, target := range path {
					if !job.TransitionTo(target) {
						errs <- fmt.Errorf("worker %d: could not transition to %q", i, target)
						return
					}
				}
				if job.Status != domain.StatusCancelled {
					errs <- fmt.Errorf("worker %d: status = %q, want cancelled", i, job.Status)
					return
				}
			}
		}(i)
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		t.Error(err)
	}
}
