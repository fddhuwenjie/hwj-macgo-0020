package scheduler

import ("context"; "errors"; "sync"; "testing"; "time")

type bug10FixedClock struct{ now time.Time }
func (c bug10FixedClock) Now() time.Time { return c.now }
type bug10FailingStore struct { mu sync.Mutex; fail bool; tasks []*Task }
func (s *bug10FailingStore) Load() ([]*Task, error) { return nil, nil }
func (s *bug10FailingStore) Save(tasks []*Task) error { s.mu.Lock(); defer s.mu.Unlock(); if s.fail { return errors.New("snapshot filesystem unavailable") }; s.tasks = append([]*Task(nil), tasks...); return nil }

func TestBug10Trigger(t *testing.T) {
 now := time.Unix(1_710_000_000, 0).UTC(); store := &bug10FailingStore{fail:true}; ran := make(chan struct{}, 1)
 s := New(func(context.Context, *Task) error { ran <- struct{}{}; return nil }, store, WithClock(bug10FixedClock{now:now}))
 ctx, cancel := context.WithCancel(context.Background()); defer cancel(); go func(){ _ = s.Run(ctx) }(); defer s.Stop()
 if err := s.Submit(&Task{ID:"route-reconcile", Generation:1, MaxAttempts:2, NextRun:now}); err == nil { t.Fatal("Submit unexpectedly succeeded") }
 select { case <-ran: t.Fatal("task ran although its submit persistence failed"); case <-time.After(250*time.Millisecond): }
}
func TestBug10Control(t *testing.T) {
 now := time.Unix(1_710_000_000, 0).UTC(); store := &bug10FailingStore{}; ran := make(chan string, 1)
 s := New(func(_ context.Context, task *Task) error { ran <- task.ID; return nil }, store, WithClock(bug10FixedClock{now:now}))
 ctx, cancel := context.WithCancel(context.Background()); defer cancel(); go func(){ _ = s.Run(ctx) }(); defer s.Stop()
 if err := s.Submit(&Task{ID:"route-reconcile", Generation:1, MaxAttempts:2, NextRun:now}); err != nil { t.Fatal(err) }
 select { case got := <-ran: if got != "route-reconcile" { t.Fatalf("ran %q", got) }; case <-time.After(time.Second): t.Fatal("persisted immediate task did not run") }
}
