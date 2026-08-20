package application

import (
	"context"
	"errors"
	"fmt"
)

type ProbeCommand struct {
	ServiceID string
	LeaseID   string
}

func (c ProbeCommand) Validate() error {
	return validateServiceID(c.ServiceID)
}

type ProbeResult struct {
	ServiceID string
	LeaseID   string
	Granted   bool
	Version   int64
	Reason    string
}

// ProbeVersionUsable checks that a query's version can be used for the next
// optimistic operation against the current aggregate.
func ProbeVersionUsable(resultVersion, currentVersion int64) bool {
	if resultVersion < 1 || currentVersion < 1 {
		return false
	}
	return resultVersion == currentVersion
}

func (s *Service) Probe(ctx context.Context, cmd ProbeCommand) (ProbeResult, error) {
	if err := cmd.Validate(); err != nil {
		return ProbeResult{}, err
	}
	if !s.repoAvailable() {
		return ProbeResult{}, ErrRepoUnavailable
	}
	var result ProbeResult
	err := s.runInTx(ctx, func(tx Tx) error {
		work, base, err := s.loadForUpdate(ctx, tx, cmd.ServiceID)
		if err != nil {
			return err
		}
		err = work.Probe(s.now())
		if err != nil {
			if errors.Is(err, ErrPermissionDenied) || errors.Is(err, ErrInvalidTransition) {
				result = ProbeResult{ServiceID: cmd.ServiceID, LeaseID: cmd.LeaseID, Granted: false, Version: work.Version(), Reason: err.Error()}
				return nil
			}
			return fmt.Errorf(`probe: %w`, err)
		}
		if err := s.persist(ctx, tx, cmd.ServiceID, base, work); err != nil {
			return err
		}
		result = ProbeResult{ServiceID: cmd.ServiceID, LeaseID: cmd.LeaseID, Granted: true, Version: work.Version()}
		return nil
	})
	s.recordAudit(ctx, AuditEvent{Type: `probe`, ServiceID: cmd.ServiceID, Version: result.Version, Reason: result.Reason})
	return result, err
}
