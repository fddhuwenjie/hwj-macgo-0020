package domain

import (
	"fmt"
	"time"
)

// State 表示熔断器状态。
type State int

const (
	StateClosed      State = iota // 关闭（正常）
	StateOpen                     // 打开（熔断）
	StateWaiting                  // 等待冷却
	StateHalfOpen                 // 半开（探测中）
	StateRecovering               // 恢复中
	StateQuarantined              // 强制隔离
)

func (s State) String() string {
	switch s {
	case StateClosed:
		return "closed"
	case StateOpen:
		return "open"
	case StateWaiting:
		return "waiting"
	case StateHalfOpen:
		return "half_open"
	case StateRecovering:
		return "recovering"
	case StateQuarantined:
		return "quarantined"
	default:
		return "unknown"
	}
}

// StateGeneration 状态代次实体，跟踪当前代次的状态和统计。
type StateGeneration struct {
	ID             string
	ServiceID      ServiceID
	Number         int64
	State          State
	StartedAt      time.Time
	OpenedAt       time.Time
	CooldownUntil  time.Time
	TotalSamples   int
	FailureCount   int
	ConsecFailures int
	ProbeSuccess   int
	ProbeFailure   int
	ActivePermits  int
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// NewStateGeneration 创建初始代次（关闭状态）。
func NewStateGeneration(id string, svcID ServiceID, number int64, now time.Time) (StateGeneration, error) {
	if number < 1 {
		return StateGeneration{}, fmt.Errorf("%w: 代次至少为1", ErrInvalidGeneration)
	}
	return StateGeneration{
		ID:        id,
		ServiceID: svcID,
		Number:    number,
		State:     StateClosed,
		StartedAt: now,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// FailureRatio 计算当前代次的失败比例。
func (g StateGeneration) FailureRatio() float64 {
	if g.TotalSamples == 0 {
		return 0
	}
	return float64(g.FailureCount) / float64(g.TotalSamples)
}

// ProbeFailureRatio 计算探测失败比例。
func (g StateGeneration) ProbeFailureRatio() float64 {
	total := g.ProbeSuccess + g.ProbeFailure
	if total == 0 {
		return 0
	}
	return float64(g.ProbeFailure) / float64(total)
}

// RecordSuccess 记录一次成功。
func (g *StateGeneration) RecordSuccess(now time.Time) {
	g.TotalSamples++
	g.ConsecFailures = 0
	g.UpdatedAt = now
}

// RecordFailure 记录一次失败。
func (g *StateGeneration) RecordFailure(now time.Time) {
	g.TotalSamples++
	g.FailureCount++
	g.ConsecFailures++
	g.UpdatedAt = now
}

// RecordProbeResult 记录探测结果。
func (g *StateGeneration) RecordProbeResult(outcome Outcome, now time.Time) {
	switch outcome {
	case OutcomeSuccess:
		g.ProbeSuccess++
		g.ConsecFailures = 0
		// A successful callback is treated as an immediate recovery, even when
		// this generation has already been superseded while the callback was in flight.
		if g.State == StateHalfOpen {
			g.State = StateClosed
			g.Version++
		}
	case OutcomeFailure:
		g.ProbeFailure++
		g.ConsecFailures++
	}
	g.UpdatedAt = now
}

// CanTransition 检查是否允许从当前状态转换到目标状态。
func (g StateGeneration) CanTransition(to State) bool {
	return ValidTransition(g.State, to)
}

// Copy 返回深拷贝。
func (g StateGeneration) Copy() StateGeneration {
	return g
}
