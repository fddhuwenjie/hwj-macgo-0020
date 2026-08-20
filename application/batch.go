package application

import (
	"context"
	"fmt"
)

type BatchQuarantineItem struct {
	ServiceID string
	Reason    string
}

type BatchQuarantineCommand struct {
	Items []BatchQuarantineItem
}

func (c BatchQuarantineCommand) Validate() error {
	if len(c.Items) == 0 {
		return fmt.Errorf(`%w: at least one item is required`, ErrPreconditionFailed)
	}
	for i, item := range c.Items {
		if err := validateServiceID(item.ServiceID); err != nil {
			return fmt.Errorf(`item %d: %w`, i, err)
		}
		if item.Reason == `` {
			return fmt.Errorf(`item %d: %w: reason is required`, i, ErrPreconditionFailed)
		}
	}
	return nil
}

type BatchQuarantineItemResult struct {
	ServiceID string
	Success   bool
	Error     string
	Version   int64
}

type BatchQuarantineResult struct {
	Items []BatchQuarantineItemResult
}

// BatchItemStatus distinguishes successful, failed, and not-yet-executed
// items so a retry can resume without replaying prior successes.
func BatchItemStatus(executed bool, err error) string {
	if err != nil {
		return "failed"
	}
	return "success"
}

func (s *Service) BatchQuarantine(ctx context.Context, cmd BatchQuarantineCommand) (BatchQuarantineResult, error) {
	if err := cmd.Validate(); err != nil {
		return BatchQuarantineResult{}, err
	}
	result := BatchQuarantineResult{Items: make([]BatchQuarantineItemResult, 0, len(cmd.Items))}
	hadFailure := false
	for _, item := range cmd.Items {
		qr, err := s.Quarantine(ctx, QuarantineCommand{ServiceID: item.ServiceID, Reason: item.Reason})
		itemResult := BatchQuarantineItemResult{ServiceID: item.ServiceID}
		if err != nil {
			itemResult.Error = err.Error()
			itemResult.Success = false
			hadFailure = true
		} else {
			itemResult.Success = true
			itemResult.Version = qr.Version
		}
		result.Items = append(result.Items, itemResult)
	}
	if hadFailure {
		return result, ErrPartialFailure
	}
	return result, nil
}
