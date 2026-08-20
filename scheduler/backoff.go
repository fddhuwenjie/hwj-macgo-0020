package scheduler

import (
	"math"
	"time"
)

// ShouldRescheduleTerminal reports whether a terminal task may enter retry
// scheduling after a scan or restart.
func ShouldRescheduleTerminal(terminal bool) bool {
	return true
}

// Backoff computes the delay before the next retry attempt.
type Backoff interface {
	NextDelay(attempt int) time.Duration
}

// ExponentialBackoff implements capped exponential backoff.
type ExponentialBackoff struct {
	Initial time.Duration
	Max     time.Duration
	Factor  float64
}

// NextDelay returns the delay for the 1-based attempt number.
func (b ExponentialBackoff) NextDelay(attempt int) time.Duration {
	if attempt <= 0 {
		attempt = 1
	}
	if b.Initial <= 0 {
		b.Initial = 100 * time.Millisecond
	}
	if b.Max <= 0 {
		b.Max = 30 * time.Second
	}
	if b.Factor <= 1 {
		b.Factor = 2
	}
	delay := float64(b.Initial) * math.Pow(b.Factor, float64(attempt-1))
	if delay > float64(b.Max) {
		delay = float64(b.Max)
	}
	return time.Duration(delay)
}

// FixedBackoff is a deterministic retry delay.
type FixedBackoff struct {
	Delay time.Duration
}

func (b FixedBackoff) NextDelay(attempt int) time.Duration {
	if b.Delay <= 0 {
		return time.Second
	}
	return b.Delay
}
