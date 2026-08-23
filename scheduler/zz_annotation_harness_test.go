package scheduler

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type bug01Clock struct{ now time.Time }

func (c bug01Clock) Now() time.Time { return c.now }

func TestBug01Trigger(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	started := make(chan uint64, 4)
	first := true
	var mu sync.Mutex
	s := New(func(_ context.Context, task *Task) error {
		mu.Lock()
		shouldFail := first
		first = false
		mu.Unlock()
		started <- task.Generation
		if shouldFail {
			return errors.New("temporary upstream failure")
		}
		return nil
	}, NewMemoryStore(), WithClock(bug01Clock{now: now}), WithBackoff(ExponentialBackoff{Initial: time.Hour, Max: time.Hour, Factor: 1}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = s.Run(ctx) }()
	defer s.Stop()

	if err := s.Submit(&Task{ID: "billing", Generation: 1, MaxAttempts: 3, NextRun: now}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-started:
		if got != 1 { t.Fatalf("first generation = %d, want 1", got) }
	case <-time.After(time.Second):
		t.Fatal("initial generation was not executed")
	}
	if err := s.Submit(&Task{ID: "billing", Generation: 2, MaxAttempts: 3, NextRun: now}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-started:
		if got != 2 { t.Fatalf("replacement generation = %d, want 2", got) }
	case <-time.After(350 * time.Millisecond):
		t.Fatal("new generation inherited the previous retry delay")
	}
}

func TestBug01Control(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	started := make(chan uint64, 1)
	s := New(func(_ context.Context, task *Task) error { started <- task.Generation; return nil }, NewMemoryStore(), WithClock(bug01Clock{now: now}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = s.Run(ctx) }()
	defer s.Stop()
	if err := s.Submit(&Task{ID: "inventory", Generation: 3, MaxAttempts: 2, NextRun: now}); err != nil { t.Fatal(err) }
	select {
	case got := <-started:
		if got != 3 { t.Fatalf("generation = %d, want 3", got) }
	case <-time.After(time.Second):
		t.Fatal("ordinary pending task was not executed")
	}
}
