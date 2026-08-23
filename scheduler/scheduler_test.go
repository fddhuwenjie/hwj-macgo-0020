package scheduler

import (
	"context"
	"errors"
	"sync"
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

func newTask(id string, max int) *Task {
	return &Task{ID: id, Generation: 1, MaxAttempts: max, Status: StatusPending}
}

func TestRunOnePersistsRetryWaitWithIncrementedAttempts(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)}
	store := NewMemoryStore()
	s := New(func(ctx context.Context, task *Task) error {
		return errors.New("boom")
	}, store, WithClock(clk), WithBackoff(FixedBackoff{Delay: 5 * time.Second}))

	task := newTask("t1", 3)
	if err := s.Submit(task); err != nil {
		t.Fatalf("submit: %v", err)
	}

	s.runOne(context.Background(), task)

	if task.Status != StatusRetryWait {
		t.Fatalf("status = %s, want retry_wait", task.Status)
	}
	if task.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1", task.Attempts)
	}
	if !task.NextRun.After(clk.Now()) {
		t.Fatalf("next_run not scheduled in the future")
	}

	persisted, err := store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(persisted) != 1 {
		t.Fatalf("persisted %d tasks, want 1", len(persisted))
	}
	got := persisted[0]
	if got.Status != StatusRetryWait {
		t.Fatalf("persisted status = %s, want retry_wait", got.Status)
	}
	if got.Attempts != 1 {
		t.Fatalf("persisted attempts = %d, want 1", got.Attempts)
	}
	if got.LastError != "boom" {
		t.Fatalf("persisted last_error = %q, want boom", got.LastError)
	}
}

func TestRestartResumesRetryRoundWithoutResettingAttempts(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)}
	store := NewMemoryStore()
	var calls int
	s1 := New(func(ctx context.Context, task *Task) error {
		calls++
		return errors.New("boom")
	}, store, WithClock(clk), WithBackoff(FixedBackoff{Delay: 5 * time.Second}))

	task := newTask("t1", 3)
	if err := s1.Submit(task); err != nil {
		t.Fatalf("submit: %v", err)
	}
	s1.runOne(context.Background(), task)

	persisted, _ := store.Load()
	restored := persisted[0]
	if restored.Status != StatusRetryWait {
		t.Fatalf("precondition: status = %s, want retry_wait", restored.Status)
	}
	if restored.Attempts != 1 {
		t.Fatalf("precondition: attempts = %d, want 1", restored.Attempts)
	}

	s2 := New(func(ctx context.Context, task *Task) error {
		calls++
		return errors.New("boom")
	}, store, WithClock(clk), WithBackoff(FixedBackoff{Delay: 5 * time.Second}))

	if err := s2.restore(context.Background()); err != nil {
		t.Fatalf("restore: %v", err)
	}
	got, ok := s2.tasks[task.ID]
	if !ok {
		t.Fatalf("task not restored")
	}
	if got.Status != StatusRetryWait {
		t.Fatalf("restored status = %s, want retry_wait", got.Status)
	}
	if got.Attempts != 1 {
		t.Fatalf("restored attempts = %d, want 1", got.Attempts)
	}

	clk.advance(got.NextRun.Sub(clk.Now()))
	s2.runOne(context.Background(), got)

	if got.Status != StatusRetryWait {
		t.Fatalf("after second failure status = %s, want retry_wait", got.Status)
	}
	if got.Attempts != 2 {
		t.Fatalf("after second failure attempts = %d, want 2", got.Attempts)
	}
	if calls != 2 {
		t.Fatalf("task fn called %d times, want 2", calls)
	}

	s2.runOne(context.Background(), got)
	if got.Status != StatusFailed {
		t.Fatalf("after final failure status = %s, want failed", got.Status)
	}
	if got.Attempts != 3 {
		t.Fatalf("after final failure attempts = %d, want 3", got.Attempts)
	}
}

func TestSuccessfulTaskUnaffected(t *testing.T) {
	clk := &fakeClock{now: time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)}
	store := NewMemoryStore()
	s := New(func(ctx context.Context, task *Task) error { return nil }, store, WithClock(clk))

	task := newTask("ok", 3)
	if err := s.Submit(task); err != nil {
		t.Fatalf("submit: %v", err)
	}
	s.runOne(context.Background(), task)

	if task.Status != StatusSucceeded {
		t.Fatalf("status = %s, want succeeded", task.Status)
	}
	if task.Attempts != 0 {
		t.Fatalf("attempts = %d, want 0", task.Attempts)
	}

	persisted, _ := store.Load()
	if persisted[0].Status != StatusSucceeded {
		t.Fatalf("persisted status = %s, want succeeded", persisted[0].Status)
	}

	s2 := New(func(ctx context.Context, task *Task) error {
		t.Fatalf("succeeded task must not be re-executed")
		return nil
	}, store, WithClock(clk))
	if err := s2.restore(context.Background()); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if _, ok := s2.tasks[task.ID]; ok {
		t.Fatalf("terminal task should not be re-enqueued on restore")
	}
}
