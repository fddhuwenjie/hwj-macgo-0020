package scheduler

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Clock is an injectable time source for deterministic scheduling.
type Clock interface {
	Now() time.Time
}

type wallClock struct{}

func (wallClock) Now() time.Time { return time.Now() }

// Option configures a Scheduler.
type Option func(*Scheduler)

// WithClock sets the scheduler time source.
func WithClock(c Clock) Option {
	return func(s *Scheduler) { s.clock = c }
}

// WithBackoff sets the retry delay strategy.
func WithBackoff(b Backoff) Option {
	return func(s *Scheduler) { s.backoff = b }
}

// Scheduler owns the in-memory task map, retry state, and worker loop.
type Scheduler struct {
	mu       sync.Mutex
	tasks    map[string]*Task
	queue    chan *Task
	fn       TaskFunc
	backoff  Backoff
	clock    Clock
	store    Store
	errCh    chan error
	doneOnce sync.Once
	done     chan struct{}
}

// New creates a Scheduler. If store is nil, tasks are kept in memory only.
func New(fn TaskFunc, store Store, opts ...Option) *Scheduler {
	if fn == nil {
		panic("scheduler: nil task function")
	}
	s := &Scheduler{
		tasks:   make(map[string]*Task),
		queue:   make(chan *Task, 64),
		fn:      fn,
		backoff: ExponentialBackoff{Initial: 100 * time.Millisecond, Max: 30 * time.Second, Factor: 2},
		clock:   wallClock{},
		store:   store,
		errCh:   make(chan error, 1),
		done:    make(chan struct{}),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Submit adds or replaces a task and persists it when a store is configured.
func (s *Scheduler) Submit(task *Task) error {
	if task == nil {
		return errors.New("scheduler: nil task")
	}
	if err := task.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	if task.CreatedAt.IsZero() {
		task.CreatedAt = now
	}
	task.UpdatedAt = now
	s.tasks[task.ID] = task
	if err := s.persistLocked(); err != nil {
		return fmt.Errorf("scheduler: persist submit: %w", err)
	}
	s.enqueue(task)
	return nil
}

// Run starts processing tasks and blocks until ctx is canceled or a fatal
// persistence error occurs.
func (s *Scheduler) Run(ctx context.Context) error {
	if err := s.restore(ctx); err != nil {
		return fmt.Errorf("scheduler: restore: %w", err)
	}
	go s.dispatch(ctx)
	for {
		select {
		case <-ctx.Done():
			s.Stop()
			return ctx.Err()
		case <-s.done:
			return nil
		case err := <-s.errCh:
			return err
		}
	}
}

// Stop closes the done channel once.
func (s *Scheduler) Stop() {
	s.doneOnce.Do(func() { close(s.done) })
}

func (s *Scheduler) restore(ctx context.Context) error {
	if s.store == nil {
		return nil
	}
	tasks, err := s.store.Load()
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	for _, task := range tasks {
		if task == nil {
			continue
		}
		if task.Terminal() {
			continue
		}
		if err := task.Validate(); err != nil {
			continue
		}
		if task.Status == StatusRunning {
			// Process crashed between persisting Running and recording the
			// retry snapshot. Recover using the captured attempts/error and
			// schedule a fresh delay so the task is not mistaken for one
			// still executing.
			attempt := task.Attempts
			if attempt <= 0 {
				attempt = 1
				task.Attempts = attempt
			}
			delay := s.backoff.NextDelay(attempt)
			task.ResumeRestart(delay, now)
		}
		s.tasks[task.ID] = task
		s.enqueue(task)
	}
	return nil
}

func (s *Scheduler) dispatch(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			s.Stop()
			return
		case task := <-s.queue:
			if task == nil || task.Terminal() {
				continue
			}
			now := s.clock.Now()
			if task.NextRun.After(now) {
				go s.waitThenEnqueue(ctx, task, task.NextRun.Sub(now))
				continue
			}
			s.runOne(ctx, task)
		}
	}
}

func (s *Scheduler) waitThenEnqueue(ctx context.Context, task *Task, delay time.Duration) {
	if delay <= 0 {
		s.enqueue(task)
		return
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		s.Stop()
	case <-timer.C:
		s.enqueue(task)
	}
}

func (s *Scheduler) runOne(ctx context.Context, task *Task) {
	s.mu.Lock()
	task.Status = StatusRunning
	task.UpdatedAt = s.clock.Now()
	if err := s.persistLocked(); err != nil {
		s.mu.Unlock()
		s.sendError(fmt.Errorf("scheduler: persist running task %s: %w", task.ID, err))
		return
	}
	s.mu.Unlock()

	err := s.fn(ctx, task)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	if err == nil {
		task.MarkSucceeded(now)
	} else if task.Attempts+1 >= task.MaxAttempts {
		task.Attempts++
		task.MarkFailed(err, now)
	} else {
		task.Attempts++
		attempt := task.Attempts
		delay := s.backoff.NextDelay(attempt)
		task.MarkRetryWait(err, attempt, delay, now)
	}
	if persistErr := s.persistLocked(); persistErr != nil {
		s.sendError(fmt.Errorf("scheduler: persist task result %s: %w", task.ID, persistErr))
		return
	}
	if !task.Terminal() {
		go s.waitThenEnqueue(ctx, task, task.NextRun.Sub(s.clock.Now()))
	}
}

func (s *Scheduler) persistLocked() error {
	if s.store == nil {
		return nil
	}
	tasks := make([]*Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		tasks = append(tasks, task)
	}
	return s.store.Save(tasks)
}

func (s *Scheduler) sendError(err error) {
	select {
	case s.errCh <- err:
	default:
	}
}
func (s *Scheduler) enqueue(task *Task) {
	select {
	case s.queue <- task:
	default:
	}
}
