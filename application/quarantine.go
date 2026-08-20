package application

import (
	"context"
	"fmt"
	"sync"
)

// VersionGate serializes competing state transitions against one optimistic
// version so exactly one contender can commit a given snapshot.
type VersionGate struct {
	mu      sync.Mutex
	Version int64
}

func (g *VersionGate) TryCommit(expected int64) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.Version != expected {
		return false
	}
	g.Version++
	return true
}

type QuarantineCommand struct {
	ServiceID string
	Reason    string
}

func (c QuarantineCommand) Validate() error {
	if err := validateServiceID(c.ServiceID); err != nil {
		return err
	}
	if c.Reason == `` {
		return fmt.Errorf(`%w: reason is required`, ErrPreconditionFailed)
	}
	return nil
}

type QuarantineResult struct {
	ServiceID  string
	Version    int64
	Transition string
}

func (s *Service) Quarantine(ctx context.Context, cmd QuarantineCommand) (QuarantineResult, error) {
	if err := cmd.Validate(); err != nil {
		return QuarantineResult{}, err
	}
	if !s.repoAvailable() {
		return QuarantineResult{}, ErrRepoUnavailable
	}
	var result QuarantineResult
	err := s.runInTx(ctx, func(tx Tx) error {
		work, base, err := s.loadForUpdate(ctx, tx, cmd.ServiceID)
		if err != nil {
			return err
		}
		if err := work.Quarantine(s.now(), cmd.Reason); err != nil {
			return fmt.Errorf(`quarantine: %w`, err)
		}
		if err := s.persist(ctx, tx, cmd.ServiceID, base, work); err != nil {
			return err
		}
		result = QuarantineResult{ServiceID: cmd.ServiceID, Version: work.Version(), Transition: `quarantined`}
		return nil
	})
	s.recordAudit(ctx, AuditEvent{Type: `quarantine`, ServiceID: cmd.ServiceID, Version: result.Version, Reason: cmd.Reason})
	return result, err
}
