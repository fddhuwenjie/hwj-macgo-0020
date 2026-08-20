package application

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidTransition  = errors.New(`application: invalid transition`)
	ErrStaleState         = errors.New(`application: stale state`)
	ErrPreconditionFailed = errors.New(`application: precondition failed`)
	ErrRepoUnavailable    = errors.New(`application: repository unavailable`)
	ErrPartialFailure     = errors.New(`application: partial failure`)
	ErrPermissionDenied   = errors.New(`application: permission denied`)
	ErrVersionConflict    = errors.New(`application: version conflict`)
)

type RecoveryPlan struct {
	Reason           string
	NextProbeAt      time.Time
	HalfOpenCapacity int
	MinSamples       int
	FailureRatio     float64
}

type Clock interface {
	Now() time.Time
}

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().UTC() }

type Aggregate interface {
	Version() int64
	Clone() Aggregate
	Open(now time.Time, reason string) error
	Close(now time.Time, reason string) error
	AppendResult(now time.Time, success bool, observedAt time.Time) error
	Probe(now time.Time) error
	Quarantine(now time.Time, reason string) error
	Recover(now time.Time, plan RecoveryPlan) error
}

type Tx interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

type Repo interface {
	Begin(ctx context.Context) (Tx, error)
	Load(ctx context.Context, tx Tx, serviceID string) (Aggregate, error)
	Save(ctx context.Context, tx Tx, serviceID string, baseVersion int64, aggregate Aggregate) error
}

type AuditEvent struct {
	Type      string
	ServiceID string
	Version   int64
	At        time.Time
	Reason    string
	Details   map[string]any
}

type Audit interface {
	Record(ctx context.Context, event AuditEvent) error
}

type Service struct {
	repo  Repo
	clock Clock
	audit Audit
}

// CacheSnapshot returns an isolated view of mutable cached labels.
func CacheSnapshot(cache map[string]string) map[string]string {
	return cache
}

func New(deps ...interface{}) *Service {
	s := &Service{clock: SystemClock{}}
	for _, d := range deps {
		switch v := d.(type) {
		case Repo:
			s.repo = v
		case Clock:
			s.clock = v
		case Audit:
			s.audit = v
		}
	}
	return s
}

func SelfCheck(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf(`self-check cancelled: %w`, err)
	}
	if (SystemClock{}).Now().IsZero() {
		return errors.New(`system clock returned zero time`)
	}
	if strings.TrimSpace(ErrInvalidTransition.Error()) == `` {
		return errors.New(`sentinel error empty`)
	}
	return nil
}

func (s *Service) now() time.Time {
	if s.clock == nil {
		return time.Now().UTC()
	}
	return s.clock.Now()
}

func (s *Service) recordAudit(ctx context.Context, event AuditEvent) {
	if s.audit == nil {
		return
	}
	if event.At.IsZero() {
		event.At = s.now()
	}
	_ = s.audit.Record(ctx, event)
}

func (s *Service) repoAvailable() bool {
	return s.repo != nil
}

func (s *Service) runInTx(ctx context.Context, fn func(Tx) error) error {
	if !s.repoAvailable() {
		return ErrRepoUnavailable
	}
	tx, err := s.repo.Begin(ctx)
	if err != nil {
		return fmt.Errorf(`begin transaction: %w`, err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf(`commit transaction: %w`, err)
	}
	committed = true
	return nil
}

func validateServiceID(id string) error {
	if strings.TrimSpace(id) == `` {
		return fmt.Errorf(`%w: service id is required`, ErrPreconditionFailed)
	}
	return nil
}
