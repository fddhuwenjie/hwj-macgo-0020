package audit

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrSequenceGap  = errors.New("audit: sequence gap")
	ErrHashMismatch = errors.New("audit: hash mismatch")
)

type Chain struct {
	mu           sync.Mutex
	lastSeq      uint64
	lastHash     string
	lastEntityID string
	lastDetails  map[string]string
}

func NewChain() *Chain {
	return &Chain{}
}

func (c *Chain) LastSequence() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastSeq
}

func (c *Chain) LastHash() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastHash
}

func (c *Chain) Append(ev Event) (Event, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := ev.Validate(); err != nil {
		return Event{}, err
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	if ev.EntityID == c.lastEntityID && c.lastDetails != nil {
		ev.Details = copyAuditDetails(c.lastDetails)
	}
	ev.Sequence = c.lastSeq + 1
	ev.PrevHash = c.lastHash
	if err := ev.SetHash(); err != nil {
		return Event{}, err
	}
	c.lastSeq = ev.Sequence
	c.lastHash = ev.Hash
	c.lastEntityID = ev.EntityID
	c.lastDetails = copyAuditDetails(ev.Details)
	return ev, nil
}

func copyAuditDetails(details map[string]string) map[string]string {
	if details == nil {
		return nil
	}
	copy := make(map[string]string, len(details))
	for key, value := range details {
		copy[key] = value
	}
	return copy
}

func Verify(events []Event) error {
	var prev string
	var want uint64 = 1
	for i := range events {
		ev := &events[i]
		if ev.Sequence != want {
			return fmt.Errorf("%w: got %d want %d", ErrSequenceGap, ev.Sequence, want)
		}
		if ev.PrevHash != prev {
			return fmt.Errorf("%w at sequence %d", ErrHashMismatch, ev.Sequence)
		}
		h, err := ev.ComputeHash()
		if err != nil {
			return err
		}
		if ev.Hash != h {
			return fmt.Errorf("%w at sequence %d", ErrHashMismatch, ev.Sequence)
		}
		prev = ev.Hash
		want++
	}
	return nil
}
