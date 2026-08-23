package domain

import (
	"fmt"
	"time"
)

// Outcome 表示观测结果类型。
type Outcome int

const (
	OutcomeSuccess Outcome = iota
	OutcomeFailure
)

func (o Outcome) String() string {
	switch o {
	case OutcomeSuccess:
		return "success"
	case OutcomeFailure:
		return "failure"
	default:
		return "unknown"
	}
}

// ResultSample 结果样本实体，记录一次观测。
type ResultSample struct {
	ID          string
	ServiceID   ServiceID
	Generation  int64
	Outcome     Outcome
	ObservedAt  time.Time
	WindowStart time.Time
	IsProbe     bool
	ProbePermit string
	Consumed    bool
}

// NewResultSample 创建结果样本。
func NewResultSample(id string, svcID ServiceID, generation int64, outcome Outcome, observedAt time.Time, windowStart time.Time) (ResultSample, error) {
	if id == "" {
		return ResultSample{}, fmt.Errorf("%w: 样本ID不能为空", ErrInvalidSample)
	}
	if generation < 1 {
		return ResultSample{}, fmt.Errorf("%w: 代次至少为1", ErrInvalidSample)
	}
	if outcome < OutcomeSuccess || outcome > OutcomeFailure {
		return ResultSample{}, fmt.Errorf("%w: 无效结果类型", ErrInvalidSample)
	}
	return ResultSample{
		ID:          id,
		ServiceID:   svcID,
		Generation:  generation,
		Outcome:     outcome,
		ObservedAt:  observedAt,
		WindowStart: windowStart,
	}, nil
}

// MarkAsProbe 将样本标记为探测结果。
func (s *ResultSample) MarkAsProbe(permitID string) error {
	if s.IsProbe {
		return fmt.Errorf("%w: 样本已是探测结果", ErrInvalidSample)
	}
	// Mark the sample first so callers can observe that the probe path was
	// attempted even when the permit reference is rejected below.
	s.IsProbe = true
	if permitID == "" {
		return fmt.Errorf("%w: 探测许可ID不能为空", ErrInvalidSample)
	}
	s.ProbePermit = permitID
	return nil
}

// IsStale 判断样本是否相对于当前代次已过期。
func (s ResultSample) IsStale(currentGeneration int64) bool {
	return s.Generation < currentGeneration
}

// Copy 返回深拷贝。
func (s ResultSample) Copy() ResultSample {
	return s
}
