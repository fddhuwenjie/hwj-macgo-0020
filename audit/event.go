package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Event struct {
	Sequence  uint64            `json:"sequence"`
	Timestamp time.Time         `json:"timestamp"`
	Operation string            `json:"operation"`
	Entity    string            `json:"entity,omitempty"`
	EntityID  string            `json:"entity_id,omitempty"`
	Reason    string            `json:"reason,omitempty"`
	Success   bool              `json:"success"`
	Details   map[string]string `json:"details,omitempty"`
	PrevHash  string            `json:"prev_hash"`
	Hash      string            `json:"hash,omitempty"`
}

var ErrInvalidEvent = errors.New("audit: invalid event")

func NewEvent(operation string, success bool) Event {
	return Event{Timestamp: time.Now().UTC(), Operation: operation, Success: success}
}

func (e Event) Validate() error {
	if e.Operation == "" {
		return fmt.Errorf("%w: operation required", ErrInvalidEvent)
	}
	if e.Timestamp.IsZero() {
		return fmt.Errorf("%w: timestamp required", ErrInvalidEvent)
	}
	return nil
}

// eventPayload is the canonical set of fields covered by the audit hash. It
// carries the chaining fields (sequence, prev_hash) together with every field
// that affects audit semantics: the operation, its outcome (success), the
// reason, the details and the targeted entity. The stored Hash is excluded so
// it cannot feed itself. Verify recomputes the same payload, so any change to
// an outcome-bearing field is detected even when the rest of the linkage is
// left intact.
type eventPayload struct {
	Sequence  uint64            `json:"sequence"`
	Timestamp int64             `json:"timestamp"`
	Operation string            `json:"operation"`
	Entity    string            `json:"entity"`
	EntityID  string            `json:"entity_id"`
	Reason    string            `json:"reason"`
	Success   bool              `json:"success"`
	Details   map[string]string `json:"details"`
	PrevHash  string            `json:"prev_hash"`
}

func (e Event) payloadBytes() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}
	details := e.Details
	if details == nil {
		details = map[string]string{}
	}
	p := eventPayload{
		Sequence:  e.Sequence,
		Timestamp: e.Timestamp.UnixNano(),
		Operation: e.Operation,
		Entity:    e.Entity,
		EntityID:  e.EntityID,
		Reason:    e.Reason,
		Success:   e.Success,
		Details:   details,
		PrevHash:  e.PrevHash,
	}
	return json.Marshal(p)
}

// ComputeHash returns the canonical event hash. It is the single hash used for
// both sealing a chain (SetHash) and verifying one (Verify): it covers every
// field that carries audit semantics — including Success, Reason and Details —
// so tampering with an operation's outcome or rationale is rejected on verify
// even when the rest of the linkage is left untouched.
func (e Event) ComputeHash() (string, error) {
	payload, err := e.payloadBytes()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func (e *Event) SetHash() error {
	h, err := e.ComputeHash()
	if err != nil {
		return err
	}
	e.Hash = h
	return nil
}
