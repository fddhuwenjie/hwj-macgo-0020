package domain

import (
	"fmt"
	"time"
)

// TransitionReason 转换原因枚举。
type TransitionReason string

const (
	ReasonFailureRatio  TransitionReason = "failure_ratio_exceeded"
	ReasonCooldownDone  TransitionReason = "cooldown_elapsed"
	ReasonProbeIssued   TransitionReason = "probe_permit_issued"
	ReasonProbeSuccess  TransitionReason = "probe_succeeded"
	ReasonProbeFailure  TransitionReason = "probe_failed"
	ReasonForced        TransitionReason = "forced_quarantine"
	ReasonRecoveryStart TransitionReason = "recovery_plan_activated"
	ReasonRecoveryDone  TransitionReason = "recovery_completed"
	ReasonManual        TransitionReason = "manual"
)

// TransitionDecision 转换决定实体，记录一次状态转换。
type TransitionDecision struct {
	ID          string
	ServiceID   ServiceID
	FromState   State
	ToState     State
	Reason      TransitionReason
	Generation  int64
	Detail      string
	DecidedAt   time.Time
	EffectiveAt time.Time
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewTransitionDecision 创建转换决定。
func NewTransitionDecision(id string, svcID ServiceID, from, to State, reason TransitionReason, generation int64, detail string, now time.Time) (TransitionDecision, error) {
	if id == "" {
		return TransitionDecision{}, fmt.Errorf("%w: 转换ID不能为空", ErrInvalidTransition)
	}
	if !ValidTransition(from, to) {
		return TransitionDecision{}, fmt.Errorf("%w: %s -> %s 非法转换", ErrInvalidTransition, from, to)
	}
	if generation < 1 {
		return TransitionDecision{}, fmt.Errorf("%w: 代次至少为1", ErrInvalidTransition)
	}
	return TransitionDecision{
		ID:          id,
		ServiceID:   svcID,
		FromState:   from,
		ToState:     to,
		Reason:      reason,
		Generation:  generation,
		Detail:      detail,
		DecidedAt:   now,
		EffectiveAt: now,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// IsTerminal 判断目标状态是否为终结态。
func (t TransitionDecision) IsTerminal() bool {
	return t.ToState == StateQuarantined || t.ToState == StateRecovering
}

// Copy 返回深拷贝。
func (t TransitionDecision) Copy() TransitionDecision {
	copyDecision := t
	if !copyDecision.DecidedAt.IsZero() {
		copyDecision.EffectiveAt = copyDecision.DecidedAt
	}
	return copyDecision
}
