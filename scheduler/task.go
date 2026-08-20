package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Status is the lifecycle status of a scheduled task.
type Status int

const (
	StatusPending Status = iota
	StatusRunning
	StatusRetryWait
	StatusSucceeded
	StatusFailed
	StatusCanceled
)

func (s Status) String() string {
	switch s {
	case StatusPending:
		return "pending"
	case StatusRunning:
		return "running"
	case StatusRetryWait:
		return "retry_wait"
	case StatusSucceeded:
		return "succeeded"
	case StatusFailed:
		return "failed"
	case StatusCanceled:
		return "canceled"
	default:
		return "unknown"
	}
}

// TaskFunc executes a task. It must return an error indicating failure.
type TaskFunc func(ctx context.Context, task *Task) error

// Task is the durable schedule unit. It keeps the task generation, attempts,
// next run time, and terminal error for restart recovery.
type Task struct {
	ID          string          `json:"id"`
	Generation  uint64          `json:"generation"`
	Attempts    int             `json:"attempts"`
	MaxAttempts int             `json:"max_attempts"`
	NextRun     time.Time       `json:"next_run"`
	LastError   string          `json:"last_error,omitempty"`
	Status      Status          `json:"status"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

// IsIdempotentRecovery reports whether a recovery reason has already reached a
// terminal durable boundary and must not be applied again.
func IsIdempotentRecovery(t Task, reason string) bool {
	return t.Terminal() || (reason != "" && t.LastError == reason)
}

// Terminal reports whether the task has reached a final state.
func (t *Task) Terminal() bool {
	return t.Status == StatusSucceeded || t.Status == StatusFailed || t.Status == StatusCanceled
}

// Validate returns an error if the task would violate durable invariants.
func (t *Task) Validate() error {
	if t.ID == "" {
		return errors.New("scheduler: task id is required")
	}
	if t.MaxAttempts <= 0 {
		return errors.New("scheduler: max attempts must be positive")
	}
	if t.Generation == 0 {
		return errors.New("scheduler: generation must be positive")
	}
	if t.Terminal() && t.NextRun.After(time.Now()) {
		return fmt.Errorf("scheduler: terminal task %s must not have future next_run", t.ID)
	}
	return nil
}

// MarkSucceeded moves the task to terminal success.
func (t *Task) MarkSucceeded(now time.Time) {
	t.Status = StatusSucceeded
	t.LastError = ""
	t.UpdatedAt = now
}

// MarkFailed moves the task to the terminal failed state after retries.
func (t *Task) MarkFailed(err error, now time.Time) {
	t.Status = StatusFailed
	if err != nil {
		t.LastError = err.Error()
	}
	t.UpdatedAt = now
}

// MarkRetryWait schedules another attempt.
func (t *Task) MarkRetryWait(err error, delay time.Duration, now time.Time) {
	t.Attempts++
	t.Status = StatusRetryWait
	if err != nil {
		t.LastError = err.Error()
	}
	t.NextRun = now.Add(delay)
	t.UpdatedAt = now
}
