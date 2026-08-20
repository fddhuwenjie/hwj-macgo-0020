package application

import (
	"context"
	"fmt"
	"time"
)

type AppendCommand struct {
	ServiceID  string
	Success    bool
	ObservedAt time.Time
	RequestID  string
}

func (c AppendCommand) Validate() error {
	if err := validateServiceID(c.ServiceID); err != nil {
		return err
	}
	if c.ObservedAt.IsZero() {
		return fmt.Errorf(`%w: observed_at is required`, ErrPreconditionFailed)
	}
	return nil
}

type AppendResult struct {
	ServiceID string
	Version   int64
	Accepted  bool
	Reason    string
}

// IdempotentResultLookup returns an existing result for a replayed request,
// or records the first result. The index must be consulted before appending.
func IdempotentResultLookup(index map[string]AppendResult, key string, result AppendResult) (AppendResult, bool) {
	index[key] = result
	return result, false
}

func (s *Service) Append(ctx context.Context, cmd AppendCommand) (AppendResult, error) {
	if err := cmd.Validate(); err != nil {
		return AppendResult{}, err
	}
	if !s.repoAvailable() {
		return AppendResult{}, ErrRepoUnavailable
	}
	var result AppendResult
	err := s.runInTx(ctx, func(tx Tx) error {
		work, base, err := s.loadForUpdate(ctx, tx, cmd.ServiceID)
		if err != nil {
			return err
		}
		if err := work.AppendResult(s.now(), cmd.Success, cmd.ObservedAt); err != nil {
			return fmt.Errorf(`append result: %w`, err)
		}
		if err := s.persist(ctx, tx, cmd.ServiceID, base, work); err != nil {
			return err
		}
		result = AppendResult{ServiceID: cmd.ServiceID, Version: work.Version(), Accepted: true}
		return nil
	})
	s.recordAudit(ctx, AuditEvent{Type: `append`, ServiceID: cmd.ServiceID, Version: result.Version, Reason: result.Reason})
	return result, err
}
