package scheduler

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type bug06Clock struct{ now time.Time }

func (c bug06Clock) Now() time.Time { return c.now }

type bug06Backoff struct {
	delay time.Duration
	calls chan int
}

func (b bug06Backoff) NextDelay(attempt int) time.Duration {
	select {
	case b.calls <- attempt:
	default:
	}
	return b.delay
}

func bug06WaitStored(t *testing.T, store *JSONStore, ready func(*Task) bool) *Task {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tasks, err := store.Load()
		if err != nil {
			t.Fatalf("load scheduler store: %v", err)
		}
		if len(tasks) == 1 && ready(tasks[0]) {
			return tasks[0]
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("timed out waiting for persisted scheduler state")
	return nil
}

func bug06Run(t *testing.T, scheduler *Scheduler) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- scheduler.Run(ctx) }()
	return cancel, done
}

func bug06Stop(t *testing.T, cancel context.CancelFunc, done <-chan error) {
	t.Helper()
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("scheduler stop: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("scheduler did not stop after cancellation")
	}
}

func TestBug06FailedAttemptPersistsRetryStateAcrossRestart(t *testing.T) {
	now := time.Unix(1_700_100_000, 0).UTC()
	delay := 45 * time.Minute
	store := NewJSONStore(filepath.Join(t.TempDir(), "tasks.json"))
	if err := store.Save([]*Task{{
		ID: "recover-report", Generation: 4, MaxAttempts: 3,
		Status: StatusPending, CreatedAt: now, UpdatedAt: now,
	}}); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	calls := make(chan int, 1)
	s := New(
		func(context.Context, *Task) error { return errors.New("archive temporarily unavailable") },
		store,
		WithClock(bug06Clock{now: now}),
		WithBackoff(bug06Backoff{delay: delay, calls: calls}),
	)
	cancel, done := bug06Run(t, s)
	defer bug06Stop(t, cancel, done)

	select {
	case attempt := <-calls:
		if attempt != 1 {
			t.Fatalf("backoff attempt = %d, want 1", attempt)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handler failure did not request backoff")
	}
	stored := bug06WaitStored(t, store, func(task *Task) bool { return task.LastError != "" })
	if stored.Status != StatusRetryWait {
		t.Fatalf("persisted status = %s, want retry_wait", stored.Status)
	}
	if stored.Attempts != 1 {
		t.Fatalf("persisted attempts = %d, want 1", stored.Attempts)
	}
	if stored.LastError != "archive temporarily unavailable" {
		t.Fatalf("persisted last error = %q", stored.LastError)
	}
	if want := now.Add(delay); !stored.NextRun.Equal(want) {
		t.Fatalf("persisted next run = %s, want %s", stored.NextRun, want)
	}

	reopened := NewJSONStore(store.Path)
	reloaded, err := reopened.Load()
	if err != nil || len(reloaded) != 1 {
		t.Fatalf("reload persisted task: count=%d err=%v", len(reloaded), err)
	}
	if reloaded[0].Status != StatusRetryWait || reloaded[0].Attempts != 1 {
		t.Fatalf("restarted state = status %s attempts %d", reloaded[0].Status, reloaded[0].Attempts)
	}
}

func TestBug06SuccessfulAttemptPersistsTerminalState(t *testing.T) {
	now := time.Unix(1_700_200_000, 0).UTC()
	store := NewJSONStore(filepath.Join(t.TempDir(), "tasks.json"))
	if err := store.Save([]*Task{{
		ID: "successful-report", Generation: 1, MaxAttempts: 2,
		Status: StatusPending, CreatedAt: now, UpdatedAt: now,
	}}); err != nil {
		t.Fatalf("seed task: %v", err)
	}
	s := New(func(context.Context, *Task) error { return nil }, store, WithClock(bug06Clock{now: now}))
	cancel, done := bug06Run(t, s)
	defer bug06Stop(t, cancel, done)
	stored := bug06WaitStored(t, store, func(task *Task) bool { return task.Status == StatusSucceeded })
	if stored.Attempts != 0 || stored.LastError != "" {
		t.Fatalf("successful state = attempts %d error %q", stored.Attempts, stored.LastError)
	}
}
