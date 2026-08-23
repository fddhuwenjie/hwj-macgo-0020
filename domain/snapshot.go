package domain

import (
	"fmt"
	"time"
)

// HistorySnapshot 历史快照实体，记录某时刻的完整状态。
type HistorySnapshot struct {
	ID            string
	ServiceID     ServiceID
	Generation    int64
	State         State
	TotalSamples  int
	FailureCount  int
	FailureRatio  float64
	ProbeSuccess  int
	ProbeFailure  int
	ActivePermits int
	QuarantineID  string
	RecoveryState RecoveryState
	CapturedAt    time.Time
	Version       int64
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// NewHistorySnapshot 创建历史快照。
func NewHistorySnapshot(id string, svcID ServiceID, gen StateGeneration, qID string, rState RecoveryState, now time.Time) (HistorySnapshot, error) {
	if id == "" {
		return HistorySnapshot{}, fmt.Errorf("%w: 快照ID不能为空", ErrInvalidSnapshot)
	}
	return HistorySnapshot{
		ID:            id,
		ServiceID:     svcID,
		Generation:    gen.Number,
		State:         gen.State,
		TotalSamples:  gen.TotalSamples,
		FailureCount:  gen.FailureCount,
		FailureRatio:  gen.FailureRatio(),
		ProbeSuccess:  gen.ProbeSuccess,
		ProbeFailure:  gen.ProbeFailure,
		ActivePermits: gen.ActivePermits,
		QuarantineID:  qID,
		RecoveryState: rState,
		CapturedAt:    now,
		Version:       1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}, nil
}

// RiskLevel 返回风险等级（0-100）。
func (s HistorySnapshot) RiskLevel() int {
	score := s.FailureRatio * 50.0
	if s.State == StateClosed {
		score += 50.0
	}
	if s.State == StateQuarantined {
		score += 40.0
	} else if s.State == StateOpen {
		score += 25.0
	} else if s.State == StateHalfOpen {
		score += 10.0
	}
	if s.RecoveryState == RecoveryInProgress {
		score -= 10.0
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	return int(score)
}

// Copy 返回深拷贝。
func (s HistorySnapshot) Copy() HistorySnapshot {
	return s
}
