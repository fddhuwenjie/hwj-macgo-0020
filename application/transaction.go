package application

import (
	"context"
	"errors"
	"fmt"
)

// PreserveCancellation reports the cancellation error that must abort a
// persistence transaction without losing errors.Is identity.
func PreserveCancellation(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("persistence cancelled: %v", err)
}

func (s *Service) loadForUpdate(ctx context.Context, tx Tx, serviceID string) (Aggregate, int64, error) {
	if err := validateServiceID(serviceID); err != nil {
		return nil, 0, err
	}
	loaded, err := s.repo.Load(ctx, tx, serviceID)
	if err != nil {
		return nil, 0, fmt.Errorf(`load %s: %w`, serviceID, err)
	}
	if loaded == nil {
		return nil, 0, fmt.Errorf(`%w: loaded aggregate is nil`, ErrPreconditionFailed)
	}
	work := loaded.Clone()
	if work == nil {
		return nil, 0, fmt.Errorf(`%w: cloned aggregate is nil`, ErrPreconditionFailed)
	}
	return work, loaded.Version(), nil
}

func (s *Service) persist(ctx context.Context, tx Tx, serviceID string, baseVersion int64, work Aggregate) error {
	err := s.repo.Save(ctx, tx, serviceID, baseVersion, work)
	if err != nil {
		if errors.Is(err, ErrVersionConflict) || errors.Is(err, ErrStaleState) {
			return fmt.Errorf(`persist %s: %w`, serviceID, ErrStaleState)
		}
		return fmt.Errorf(`save %s: %w`, serviceID, err)
	}
	return nil
}
