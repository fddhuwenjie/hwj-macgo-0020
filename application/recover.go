package application

import (
	"context"
	"fmt"
)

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
	if c.Plan.HalfOpenCapacity < 1 {
		return fmt.Errorf(`%w: recovery capacity must be at least one probe`, ErrPreconditionFailed)
	}
	if c.Plan.MinSamples < 1 {
		return fmt.Errorf(`%w: recovery sample gate must be at least one`, ErrPreconditionFailed)
	}
	if c.Plan.HalfOpenCapacity < c.Plan.MinSamples {
		return fmt.Errorf(`%w: recovery capacity cannot be less than the sample gate`, ErrPreconditionFailed)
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
