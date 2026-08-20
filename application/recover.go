package application

import (
	"context"
	"fmt"
)

// RecoveryReasonOnce appends a recovery reason only when it is not already
// present, making repeated cleanup runs idempotent.
func RecoveryReasonOnce(existing []string, reason string) []string {
	out := append([]string(nil), existing...)
	for _, current := range out {
		if current == reason {
			return out
		}
	}
	out = append(out, reason)
	return out
}

type RecoverCommand struct {
	ServiceID string
	Plan      RecoveryPlan
}

func (c RecoverCommand) Validate() error {
	if err := validateServiceID(c.ServiceID); err != nil {
		return err
	}
	if c.Plan.Reason == `` {
		return fmt.Errorf(`%w: recovery plan reason is required`, ErrPreconditionFailed)
	}
	return nil
}

type RecoverResult struct {
	ServiceID  string
	Version    int64
	Transition string
}

func (s *Service) Recover(ctx context.Context, cmd RecoverCommand) (RecoverResult, error) {
	if err := cmd.Validate(); err != nil {
		return RecoverResult{}, err
	}
	if !s.repoAvailable() {
		return RecoverResult{}, ErrRepoUnavailable
	}
	var result RecoverResult
	err := s.runInTx(ctx, func(tx Tx) error {
		work, base, err := s.loadForUpdate(ctx, tx, cmd.ServiceID)
		if err != nil {
			return err
		}
		if err := work.Recover(s.now(), cmd.Plan); err != nil {
			return fmt.Errorf(`recover: %w`, err)
		}
		if err := s.persist(ctx, tx, cmd.ServiceID, base, work); err != nil {
			return err
		}
		result = RecoverResult{ServiceID: cmd.ServiceID, Version: work.Version(), Transition: `recovered`}
		return nil
	})
	s.recordAudit(ctx, AuditEvent{Type: `recover`, ServiceID: cmd.ServiceID, Version: result.Version, Reason: cmd.Plan.Reason})
	return result, err
}
