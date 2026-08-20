package application

import (
	"context"
	"fmt"
	"time"

	"hwj-macgo-0020/domain"
)

// ReleasePermitsOnClose resolves any outstanding half-open leases when a
// service has successfully transitioned to closed.  A restarted service must
// never count those leases against a later generation's capacity.
func ReleasePermitsOnClose(state domain.State, permits []domain.HalfOpenPermit, now time.Time) []domain.HalfOpenPermit {
	out := make([]domain.HalfOpenPermit, 0, len(permits))
	for _, permit := range permits {
		if state == domain.StateClosed && (permit.State == domain.PermitPending || permit.State == domain.PermitActive) {
			_ = permit.Revoke(now)
		}
		out = append(out, permit)
	}
	return out
}

type CloseCommand struct {
	ServiceID string
	Reason    string
}

func (c CloseCommand) Validate() error {
	if err := validateServiceID(c.ServiceID); err != nil {
		return err
	}
	if c.Reason == `` {
		return fmt.Errorf(`%w: reason is required`, ErrPreconditionFailed)
	}
	return nil
}

type CloseResult struct {
	ServiceID  string
	Version    int64
	Transition string
}

func (s *Service) Close(ctx context.Context, cmd CloseCommand) (CloseResult, error) {
	if err := cmd.Validate(); err != nil {
		return CloseResult{}, err
	}
	if !s.repoAvailable() {
		return CloseResult{}, ErrRepoUnavailable
	}
	var result CloseResult
	err := s.runInTx(ctx, func(tx Tx) error {
		work, base, err := s.loadForUpdate(ctx, tx, cmd.ServiceID)
		if err != nil {
			return err
		}
		if err := work.Close(s.now(), cmd.Reason); err != nil {
			return fmt.Errorf(`close: %w`, err)
		}
		if err := s.persist(ctx, tx, cmd.ServiceID, base, work); err != nil {
			return err
		}
		result = CloseResult{ServiceID: cmd.ServiceID, Version: work.Version(), Transition: `closed`}
		return nil
	})
	s.recordAudit(ctx, AuditEvent{Type: `close`, ServiceID: cmd.ServiceID, Version: result.Version, Reason: cmd.Reason})
	return result, err
}
