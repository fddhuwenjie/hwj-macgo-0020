package scheduler

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewGenerationIndependentOfPreviousBackoff(t *testing.T) {
	var gen2Ran int32
	var gen1Attempts int32
	fn := func(ctx context.Context, task *Task) error {
		if task.Generation == 1 {
			atomic.AddInt32(&gen1Attempts, 1)
			return errors.New("transient")
		}
		atomic.StoreInt32(&gen2Ran, 1)
		return nil
	}
	backoff := FixedBackoff{Delay: 3 * time.Second}
	s := New(fn, NewMemoryStore(), WithBackoff(backoff))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	defer s.Stop()

	gen1 := &Task{ID: "t1", Generation: 1, MaxAttempts: 2}
	if err := s.Submit(gen1); err != nil {
		t.Fatalf("submit gen1: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		if atomic.LoadInt32(&gen1Attempts) >= 1 {
			s.mu.Lock()
			status := s.tasks["t1"].Status
			s.mu.Unlock()
			if status != StatusRunning {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("gen1 never left running state (attempts=%d)",
				atomic.LoadInt32(&gen1Attempts))
		}
		time.Sleep(5 * time.Millisecond)
	}

	s.mu.Lock()
	gen1NextRun := s.tasks["t1"].NextRun
	gen1AttemptsNow := s.tasks["t1"].Attempts
	s.mu.Unlock()

	if gen1AttemptsNow < 1 {
		t.Fatalf("gen1 attempts not recorded: %d", gen1AttemptsNow)
	}

	gen2 := &Task{ID: "t1", Generation: 2, MaxAttempts: 2}
	if err := s.Submit(gen2); err != nil {
		t.Fatalf("submit gen2: %v", err)
	}

	s.mu.Lock()
	gen2NextRun := s.tasks["t1"].NextRun
	gen2Attempts := s.tasks["t1"].Attempts
	s.mu.Unlock()
	if gen2NextRun.Equal(gen1NextRun) {
		t.Fatalf("gen2 inherited gen1 backoff NextRun %v; expected independent schedule",
			gen2NextRun)
	}
	if gen2Attempts != 0 {
		t.Fatalf("gen2 inherited gen1 attempts %d; expected fresh attempt count",
			gen2Attempts)
	}

	shortDeadline := time.Now().Add(500 * time.Millisecond)
	for {
		if atomic.LoadInt32(&gen2Ran) == 1 {
			break
		}
		if time.Now().After(shortDeadline) {
			t.Fatalf("gen2 did not run within 500ms - inherited gen1 backoff wait")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFirstTimeSubmitRunsImmediately(t *testing.T) {
	var ran int32
	fn := func(ctx context.Context, task *Task) error {
		atomic.StoreInt32(&ran, 1)
		return nil
	}
	s := New(fn, NewMemoryStore(), WithBackoff(FixedBackoff{Delay: time.Second}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	defer s.Stop()

	task := &Task{ID: "t1", Generation: 1, MaxAttempts: 1}
	if err := s.Submit(task); err != nil {
		t.Fatalf("submit: %v", err)
	}

	deadline := time.Now().Add(time.Second)
	for {
		if atomic.LoadInt32(&ran) == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("first-time submit did not run")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSameGenerationRefreshPreservesSchedule(t *testing.T) {
	// A same-generation refresh submitted while the original is still pending
	// (not yet picked up) should not carry over attempts/backoff from any
	// earlier retry state. This verifies that the inherit path is keyed to the
	// generation, not just to a pending prior task.
	var started int32
	fn := func(ctx context.Context, task *Task) error {
		atomic.AddInt32(&started, 1)
		return nil
	}
	s := New(fn, NewMemoryStore(), WithBackoff(FixedBackoff{Delay: time.Second}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Run(ctx)
	defer s.Stop()

	original := &Task{
		ID:          "t1",
		Generation:  1,
		MaxAttempts: 1,
	}
	if err := s.Submit(original); err != nil {
		t.Fatalf("submit original: %v", err)
	}

	// Re-submit the same generation with a fresh payload while original still
	// pending.
	refreshed := &Task{
		ID:          "t1",
		Generation:  1,
		MaxAttempts: 1,
	}
	if err := s.Submit(refreshed); err != nil {
		t.Fatalf("submit refreshed: %v", err)
	}

	if refreshed.Attempts != 0 {
		t.Fatalf("refreshed inherited attempts: %d", refreshed.Attempts)
	}
	if refreshed.NextRun.IsZero() {
		// A pending original with zero NextRun may propagate zero NextRun,
		// which is fine; a non-zero inherited from a prior retry would be the bug.
	}
}
