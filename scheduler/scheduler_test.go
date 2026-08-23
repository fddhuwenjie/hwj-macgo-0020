package scheduler

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (f *fakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeClock) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

type failingStore struct {
	mu       sync.Mutex
	tasks    []*Task
	failNext int32
}

func (s *failingStore) Load() ([]*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Task, len(s.tasks))
	copy(out, s.tasks)
	return out, nil
}

func (s *failingStore) Save(tasks []*Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if atomic.LoadInt32(&s.failNext) > 0 {
		atomic.AddInt32(&s.failNext, -1)
		return errors.New("store: simulated failure")
	}
	s.tasks = append([]*Task(nil), tasks...)
	for _, t := range s.tasks {
		clone := *t
		_ = clone
	}
	return nil
}

func newScheduler(t *testing.T, store Store, clock Clock) (*Scheduler, *int32) {
	t.Helper()
	var executed int32
	var failCount int32 = 1
	s := New(func(ctx context.Context, task *Task) error {
		atomic.AddInt32(&executed, 1)
		return nil
	}, store, WithClock(clock))
	if fs, ok := store.(*failingStore); ok {
		_ = fs
	}
	return s, &failCount
}

func TestSubmitPersistFailureLeavesNoGhostExecution(t *testing.T) {
	store := &failingStore{failNext: 1}
	clock := &fakeClock{now: time.Unix(1000, 0)}
	var executed int32
	s := New(func(ctx context.Context, task *Task) error {
		atomic.AddInt32(&executed, 1)
		return nil
	}, store, WithClock(clock))

	// Configure the store to fail the next Save call.
	store.failNext = 1

	task := &Task{
		ID:          "immediate-task",
		Generation:  1,
		MaxAttempts: 3,
		NextRun:     clock.Now(),
	}
	if err := s.Submit(task); err == nil {
		t.Fatalf("expected Submit to fail when persistence fails")
	}

	// No worker is running, but the queue must not contain the task. We verify
	// by starting Run briefly and ensuring the task function is never invoked.
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- s.Run(ctx) }()
	<-ctx.Done()
	cancel()
	<-runErr

	if got := atomic.LoadInt32(&executed); got != 0 {
		t.Fatalf("ghost execution detected: task function ran %d times after failed submit", got)
	}

	// The task must not be present in memory either.
	s.mu.Lock()
	_, present := s.tasks[task.ID]
	s.mu.Unlock()
	if present {
		t.Fatalf("failed-to-persist task should be absent from in-memory state")
	}
}

func TestSubmitRetriesAfterFailureExecutesExactlyOnce(t *testing.T) {
	store := &failingStore{}
	clock := &fakeClock{now: time.Unix(2000, 0)}
	var executed int32
	var execMu sync.Mutex
	executionTimes := []time.Time{}
	s := New(func(ctx context.Context, task *Task) error {
		execMu.Lock()
		executionTimes = append(executionTimes, clock.Now())
		execMu.Unlock()
		atomic.AddInt32(&executed, 1)
		return nil
	}, store, WithClock(clock))

	// Start the scheduler.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- s.Run(ctx) }()

	// First submit fails because persistence fails.
	store.failNext = 1
	task := &Task{
		ID:          "retry-task",
		Generation:  1,
		MaxAttempts: 3,
		NextRun:     clock.Now(),
	}
	if err := s.Submit(task); err == nil {
		t.Fatalf("expected first Submit to fail")
	}

	// Wait long enough to be sure no background dispatch happens.
	time.Sleep(50 * time.Millisecond)
	if got := atomic.LoadInt32(&executed); got != 0 {
		t.Fatalf("ghost execution after failed submit: %d", got)
	}

	// Retry the submit. Persistence now succeeds, the task should run exactly once.
	if err := s.Submit(task); err != nil {
		t.Fatalf("retry Submit failed: %v", err)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(&executed) >= 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := atomic.LoadInt32(&executed); got != 1 {
		t.Fatalf("expected exactly one execution after retry, got %d", got)
	}

	cancel()
	<-runErr
}

func TestSubmitFutureTaskScheduledAfterPersistSuccess(t *testing.T) {
	store := &failingStore{}
	now := time.Unix(3000, 0)
	clock := &fakeClock{now: now}
	var executed int32
	s := New(func(ctx context.Context, task *Task) error {
		atomic.AddInt32(&executed, 1)
		return nil
	}, store, WithClock(clock))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runErr := make(chan error, 1)
	go func() { runErr <- s.Run(ctx) }()

	future := now.Add(100 * time.Millisecond)
	task := &Task{
		ID:          "future-task",
		Generation:  1,
		MaxAttempts: 3,
		NextRun:     future,
	}
	if err := s.Submit(task); err != nil {
		t.Fatalf("Submit failed: %v", err)
	}

	// Advance time past NextRun and verify the task fires once.
	clock.advance(150 * time.Millisecond)
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(&executed) >= 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := atomic.LoadInt32(&executed); got != 1 {
		t.Fatalf("expected future task to execute exactly once, got %d", got)
	}

	cancel()
	<-runErr
}
