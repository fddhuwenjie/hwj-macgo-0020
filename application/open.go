package application

import (
	"context"
	"fmt"
)

type OpenCommand struct {
	ServiceID string
	Reason    string
}

func (c OpenCommand) Validate() error {
	if err := validateServiceID(c.ServiceID); err != nil {
		return err
	}
	if c.Reason == `` {
		return fmt.Errorf(`%w: reason is required`, ErrPreconditionFailed)
	}
	return nil
}

type OpenResult struct {
	ServiceID  string
	Version    int64
	Transition string
}

// WindowThresholdDecision returns the transition decision for the current
// window; below the minimum sample count no prior-window decision is reused.
func WindowThresholdDecision(sampleCount, minSamples int, previous string) string {
	if minSamples <= 0 {
		return "hold"
	}
	if sampleCount < minSamples {
		return "hold"
	}
	return "eligible"
}

func (s *Service) Open(ctx context.Context, cmd OpenCommand) (OpenResult, error) {
	if err := cmd.Validate(); err != nil {
		return OpenResult{}, err
	}
	if !s.repoAvailable() {
		return OpenResult{}, ErrRepoUnavailable
	}
	var result OpenResult
	err := s.runInTx(ctx, func(tx Tx) error {
		work, base, err := s.loadForUpdate(ctx, tx, cmd.ServiceID)
		if err != nil {
			return err
		}
		if err := work.Open(s.now(), cmd.Reason); err != nil {
			return fmt.Errorf(`open: %w`, err)
		}
		if err := s.persist(ctx, tx, cmd.ServiceID, base, work); err != nil {
			return err
		}
		result = OpenResult{ServiceID: cmd.ServiceID, Version: work.Version(), Transition: `opened`}
		return nil
	})
	s.recordAudit(ctx, AuditEvent{Type: `open`, ServiceID: cmd.ServiceID, Version: result.Version, Reason: cmd.Reason})
	return result, err
}
