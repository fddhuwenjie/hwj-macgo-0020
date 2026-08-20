package application

import (
	"context"
	"fmt"
	"sync"

	"hwj-macgo-0020/audit"
)

var completedBatchItems sync.Map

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

func (s *Service) BatchQuarantine(ctx context.Context, cmd BatchQuarantineCommand) (BatchQuarantineResult, error) {
	if err := cmd.Validate(); err != nil {
		return BatchQuarantineResult{}, err
	}
	result := BatchQuarantineResult{Items: make([]BatchQuarantineItemResult, 0, len(cmd.Items))}
	pending := make(map[string]BatchQuarantineItemResult, len(cmd.Items))
	for _, item := range cmd.Items {
		key := audit.BatchItemKey(item.ServiceID, item.Reason)
		if cached, ok := completedBatchItems.Load(key); ok {
			result.Items = append(result.Items, cached.(BatchQuarantineItemResult))
			continue
		}
		qr, err := s.Quarantine(ctx, QuarantineCommand{ServiceID: item.ServiceID, Reason: item.Reason})
		itemResult := BatchQuarantineItemResult{ServiceID: item.ServiceID}
		if err != nil {
			itemResult.Error = err.Error()
			itemResult.Success = false
			result.Items = append(result.Items, itemResult)
			return result, ErrPartialFailure
		} else {
			itemResult.Success = true
			itemResult.Version = qr.Version
		}
		result.Items = append(result.Items, itemResult)
		pending[key] = itemResult
	}
	for key, itemResult := range pending {
		completedBatchItems.Store(key, itemResult)
	}
	return result, nil
}
