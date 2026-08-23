package scheduler

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type fakeClock struct {
	t atomic.Int64
}

func (f *fakeClock) Now() time.Time { return time.Unix(f.t.Load(), 0).UTC() }
func (f *fakeClock) Advance(d time.Duration) {
	for {
		cur := f.t.Load()
		next := time.Unix(cur, 0).UTC().Add(d).Unix()
		if f.t.CompareAndSwap(cur, next) {
			return
		}
	}
}

func newTask(id string) *Task {
	return &Task{
		ID:          id,
		Generation:  1,
		MaxAttempts: 3,
		NextRun:     time.Unix(1, 0).UTC(),
		Status:      StatusPending,
	}
}

// TestRunOneRetryPersistsRetryWait reproduces the original bug: a task that
// failed and was scheduled for retry was persisted as status=running because
// MarkRetryWait skipped the status transition when the task was already
// running. After a restart the task looked as though it were still executing
// and its attempts/next_run contradicted the persisted failure snapshot.
func TestRunOneRetryPersistsRetryWait(t *testing.T) {
	store := NewMemoryStore()
	var calls int32
	fn := func(ctx context.Context, task *Task) error {
		atomic.AddInt32(&calls, 1)
		return errors.New("boom")
	}
	clock := &fakeClock{}
	clock.t.Store(time.Unix(1, 0).UTC().Unix())
	s := New(fn, store, WithClock(clock), WithBackoff(FixedBackoff{Delay: time.Hour}))
	task := newTask("rt")
	if err := s.Submit(task); err != nil {
		t.Fatalf("submit: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Run(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("run: %v", err)
	}

	persisted := mustLoadOne(t, store)
	if persisted.Status != StatusRetryWait {
		t.Fatalf("expected retry_wait after failure, got %s", persisted.Status)
	}
	if !persisted.NextRun.After(clock.Now()) {
		t.Fatalf("next_run not scheduled: %v", persisted.NextRun)
	}
	if persisted.Attempts != 1 {
		t.Fatalf("expected attempts=1, got %d", persisted.Attempts)
	}
	if persisted.LastError != "boom" {
		t.Fatalf("last error not preserved: %q", persisted.LastError)
	}

	// Simulate a restart: the in-memory map should reload from the store with
	// the failure snapshot intact and the task back in retry_wait.
	s2 := New(fn, store, WithClock(clock), WithBackoff(FixedBackoff{Delay: time.Hour}))
	if err := s2.restore(context.Background()); err != nil {
		t.Fatalf("restore: %v", err)
	}
	reloaded := mustLoadOne(t, store)
	if reloaded.Status != StatusRetryWait {
		t.Fatalf("reloaded status changed: %s", reloaded.Status)
	}
	if reloaded.Attempts != 1 || reloaded.LastError != "boom" {
		t.Fatalf("failure snapshot lost on restore: attempts=%d err=%q", reloaded.Attempts, reloaded.LastError)
	}
	if !reloaded.NextRun.After(clock.Now()) {
		t.Fatalf("reloaded next_run should remain in the future: %v", reloaded.NextRun)
	}
}

// TestRestoreReclassifiesRunningOnRestart covers the case where the process
// crashed after the task was persisted as running but before the retry
// snapshot was written. The store still has status=running, which on a naive
// reload would look like the task is still executing. Restore must move it
// back to retry_wait using the previously captured failure snapshot.
func TestRestoreReclassifiesRunningOnRestart(t *testing.T) {
	store := NewMemoryStore()
	clock := &fakeClock{}
	clock.t.Store(time.Unix(1, 0).UTC().Unix())
	s := New(func(ctx context.Context, task *Task) error { return nil }, store,
		WithClock(clock), WithBackoff(FixedBackoff{Delay: time.Hour}))
	running := newTask("rt")
	running.Status = StatusRunning
	running.Attempts = 1
	running.LastError = "boom"
	running.NextRun = time.Time{}
	if err := store.Save([]*Task{running}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if err := s.restore(context.Background()); err != nil {
		t.Fatalf("restore: %v", err)
	}
	reloaded := mustLoadOne(t, store)
	if reloaded.Status != StatusRetryWait {
		t.Fatalf("running task not reclassified: %s", reloaded.Status)
	}
	if reloaded.Attempts != 1 || reloaded.LastError != "boom" {
		t.Fatalf("failure snapshot lost: attempts=%d err=%q", reloaded.Attempts, reloaded.LastError)
	}
	if !reloaded.NextRun.After(clock.Now()) {
		t.Fatalf("next_run not rescheduled: %v", reloaded.NextRun)
	}
}

// TestSucceededTaskHasCleanSnapshot confirms the normal completion path is
// not broken: a task that succeeds must clear NextRun, LastError, and remain
// terminal, and it must not be re-enqueued on restore.
func TestSucceededTaskHasCleanSnapshot(t *testing.T) {
	store := NewMemoryStore()
	clock := &fakeClock{}
	clock.t.Store(time.Unix(1, 0).UTC().Unix())
	var calls int32
	fn := func(ctx context.Context, task *Task) error {
		atomic.AddInt32(&calls, 1)
		return nil
	}
	s := New(fn, store, WithClock(clock), WithBackoff(FixedBackoff{Delay: time.Hour}))
	task := newTask("ok")
	if err := s.Submit(task); err != nil {
		t.Fatalf("submit: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Run(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("run: %v", err)
	}

	persisted := mustLoadOne(t, store)
	if persisted.Status != StatusSucceeded {
		t.Fatalf("expected succeeded, got %s", persisted.Status)
	}
	if persisted.NextRun != (time.Time{}) {
		t.Fatalf("next_run must be zero on success, got %v", persisted.NextRun)
	}
	if persisted.LastError != "" {
		t.Fatalf("last error must be empty on success, got %q", persisted.LastError)
	}

	s2 := New(fn, store, WithClock(clock), WithBackoff(FixedBackoff{Delay: time.Hour}))
	if err := s2.restore(context.Background()); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := mustLoadOne(t, store); got.Status != StatusSucceeded {
		t.Fatalf("succeeded task should not be reclassified on restore: %s", got.Status)
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("succeeded task should not be re-run on restore: calls=%d", calls)
	}
}

// TestRunOneFailureUntilTerminal drives runOne directly until a task that
// always fails exhausts its retries. It confirms the attempts counter
// advances, the task reaches the terminal failed state, and the snapshot is
// clean (no next_run, last error preserved).
func TestRunOneFailureUntilTerminal(t *testing.T) {
	store := NewMemoryStore()
	clock := &fakeClock{}
	clock.t.Store(time.Unix(1, 0).UTC().Unix())
	calls := int32(0)
	fn := func(ctx context.Context, task *Task) error {
		atomic.AddInt32(&calls, 1)
		return errors.New("boom")
	}
	s := New(fn, store, WithClock(clock), WithBackoff(FixedBackoff{Delay: time.Microsecond}))

	task := newTask("fail")
	task.MaxAttempts = 2
	if err := s.Submit(task); err != nil {
		t.Fatalf("submit: %v", err)
	}

	// First run: task fails, retries are scheduled.
	s.runOne(context.Background(), task)
	first := mustLoadOne(t, store)
	if first.Status != StatusRetryWait {
		t.Fatalf("expected retry_wait after first failure, got %s", first.Status)
	}
	if first.Attempts != 1 {
		t.Fatalf("expected attempts=1 after first run, got %d", first.Attempts)
	}
	if !first.NextRun.After(clock.Now()) {
		t.Fatalf("expected future next_run, got %v", first.NextRun)
	}
	if first.LastError != "boom" {
		t.Fatalf("last error lost: %q", first.LastError)
	}

	// Second run: task fails again and exhausts MaxAttempts.
	clock.Advance(first.NextRun.Sub(clock.Now()))
	s.runOne(context.Background(), task)
	final := mustLoadOne(t, store)
	if final.Status != StatusFailed {
		t.Fatalf("expected failed after retries, got %s", final.Status)
	}
	if final.Attempts != 2 {
		t.Fatalf("expected attempts=2, got %d", final.Attempts)
	}
	if final.NextRun != (time.Time{}) {
		t.Fatalf("next_run must be zero on failure, got %v", final.NextRun)
	}
	if final.LastError != "boom" {
		t.Fatalf("last error lost: %q", final.LastError)
	}
	if got := atomic.LoadInt32(&calls); got != 2 {
		t.Fatalf("expected 2 executions, got %d", got)
	}
}

func mustLoadOne(t *testing.T, store Store) *Task {
	t.Helper()
	tasks, err := store.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(tasks) != 1 {
		t.Fatalf("expected one task, got %d", len(tasks))
	}
	return tasks[0]
}
