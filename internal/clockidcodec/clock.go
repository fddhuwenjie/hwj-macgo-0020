package clockidcodec

import (
	"context"
	"sync"
	"time"
)

// Clock is an injectable time source used by domain and persistence layers.
type Clock interface {
	Now() time.Time
}

// ClockFunc adapts a function to the Clock interface.
type ClockFunc func() time.Time

func (f ClockFunc) Now() time.Time {
	if f == nil {
		return time.Time{}
	}
	return f()
}

// RealClock returns the current wall-clock time.
type RealClock struct{}

func NewRealClock() Clock {
	return RealClock{}
}

func (RealClock) Now() time.Time {
	return time.Now()
}

// FrozenClock is a deterministic clock for tests and replay.
type FrozenClock struct {
	mu sync.RWMutex
	t  time.Time
}

func NewFrozenClock(t time.Time) *FrozenClock {
	if t.IsZero() {
		t = time.Unix(0, 0).UTC()
	}
	return &FrozenClock{t: t}
}

func (c *FrozenClock) Now() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.t
}

func (c *FrozenClock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

func (c *FrozenClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// OffsetClock returns a clock shifted by a fixed duration.
type OffsetClock struct {
	base   Clock
	offset time.Duration
}

func NewOffsetClock(base Clock, offset time.Duration) *OffsetClock {
	if base == nil {
		base = NewRealClock()
	}
	return &OffsetClock{base: base, offset: offset}
}

func (c *OffsetClock) Now() time.Time {
	return c.base.Now().Add(c.offset)
}

// SleepCtx sleeps for d or until ctx is done.
func SleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
