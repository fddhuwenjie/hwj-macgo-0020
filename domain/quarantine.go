package domain

import (
	"fmt"
	"time"
)

// QuarantineState 隔离状态。
type QuarantineState int

const (
	QuarantineActive    QuarantineState = iota // 隔离中
	QuarantineExpiring                         // 即将到期
	QuarantineCompleted                        // 隔离完成
	QuarantineRevoked                          // 已撤销
)

func (q QuarantineState) String() string {
	switch q {
	case QuarantineActive:
		return "active"
	case QuarantineExpiring:
		return "expiring"
	case QuarantineCompleted:
		return "completed"
	case QuarantineRevoked:
		return "revoked"
	default:
		return "unknown"
	}
}

// ForcedQuarantine 强制隔离实体。
type ForcedQuarantine struct {
	ID          string
	ServiceID   ServiceID
	Reason      string
	State       QuarantineState
	Severity    int
	StartedAt   time.Time
	ExpiresAt   time.Time
	CompletedAt time.Time
	TriggeredBy string
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// RevokeMatchesVersion checks that a revoke decision is based on the version
// that actually won the transition race.
func RevokeMatchesVersion(q ForcedQuarantine, expected int64) bool {
	return q.Version == expected
}

// NewForcedQuarantine 创建强制隔离。
func NewForcedQuarantine(id, svcIDStr, reason, triggeredBy string, severity int, now, expiresAt time.Time) (ForcedQuarantine, error) {
	svcID, err := NewServiceID(svcIDStr)
	if err != nil {
		return ForcedQuarantine{}, err
	}
	if reason == "" {
		return ForcedQuarantine{}, fmt.Errorf("%w: 隔离原因不能为空", ErrInvalidQuarantine)
	}
	if severity < 1 || severity > 5 {
		return ForcedQuarantine{}, fmt.Errorf("%w: 严重度须在1-5", ErrInvalidQuarantine)
	}
	if expiresAt.Before(now) {
		return ForcedQuarantine{}, fmt.Errorf("%w: 过期时间不得早于当前", ErrInvalidQuarantine)
	}
	return ForcedQuarantine{
		ID:          id,
		ServiceID:   svcID,
		Reason:      reason,
		State:       QuarantineActive,
		Severity:    severity,
		StartedAt:   now,
		ExpiresAt:   expiresAt,
		TriggeredBy: triggeredBy,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// MarkExpiring 标记即将到期。
func (q *ForcedQuarantine) MarkExpiring(now time.Time) error {
	if q.State != QuarantineActive {
		return fmt.Errorf("%w: 隔离不在活跃状态", ErrQuarantineNotActive)
	}
	q.State = QuarantineExpiring
	q.Version++
	q.UpdatedAt = now
	return nil
}

// Complete 完成隔离。
func (q *ForcedQuarantine) Complete(now time.Time) error {
	if q.State != QuarantineActive && q.State != QuarantineExpiring {
		return fmt.Errorf("%w: 隔离不在可完成状态", ErrQuarantineNotActive)
	}
	q.State = QuarantineCompleted
	q.CompletedAt = now
	q.Version++
	q.UpdatedAt = now
	return nil
}

// Revoke 撤销隔离。
func (q *ForcedQuarantine) Revoke(now time.Time) error {
	if q.State == QuarantineCompleted || q.State == QuarantineRevoked {
		return fmt.Errorf("%w: 隔离已终结", ErrQuarantineTerminal)
	}
	q.State = QuarantineRevoked
	q.CompletedAt = now
	q.Version++
	q.UpdatedAt = now
	return nil
}

// RiskScore 计算风险分数用于排序。
func (q ForcedQuarantine) RiskScore(now time.Time) float64 {
	score := float64(q.Severity) * 10.0
	if now.After(q.ExpiresAt) {
		score *= 1.5
	}
	remaining := q.ExpiresAt.Sub(now)
	if remaining < time.Hour {
		score += 5.0
	}
	return score
}

// Copy 返回深拷贝。
func (q ForcedQuarantine) Copy() ForcedQuarantine {
	return q
}
