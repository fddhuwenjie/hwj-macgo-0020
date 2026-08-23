package domain

import (
	"fmt"
	"time"
)

// RecoveryState 恢复计划状态。
type RecoveryState int

const (
	RecoveryPlanned    RecoveryState = iota // 已规划
	RecoveryInProgress                      // 进行中
	RecoveryCompleted                       // 已完成
	RecoveryFailed                          // 已失败
	RecoveryCancelled                       // 已取消
)

func (r RecoveryState) String() string {
	switch r {
	case RecoveryPlanned:
		return "planned"
	case RecoveryInProgress:
		return "in_progress"
	case RecoveryCompleted:
		return "completed"
	case RecoveryFailed:
		return "failed"
	case RecoveryCancelled:
		return "cancelled"
	default:
		return "unknown"
	}
}

// RecoveryStep 恢复步骤。
type RecoveryStep struct {
	Name       string
	Done       bool
	ExecutedAt time.Time
	Error      string
}

// RecoveryPlan 恢复计划实体。
type RecoveryPlan struct {
	ID          string
	ServiceID   ServiceID
	State       RecoveryState
	Steps       []RecoveryStep
	CurrentStep int
	StartedAt   time.Time
	CompletedAt time.Time
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewRecoveryPlan 创建恢复计划。
func NewRecoveryPlan(id string, svcID ServiceID, stepNames []string, now time.Time) (RecoveryPlan, error) {
	if id == "" {
		return RecoveryPlan{}, fmt.Errorf("%w: 计划ID不能为空", ErrInvalidRecovery)
	}
	if len(stepNames) == 0 {
		return RecoveryPlan{}, fmt.Errorf("%w: 至少需要一个步骤", ErrInvalidRecovery)
	}
	steps := make([]RecoveryStep, len(stepNames))
	for i, name := range stepNames {
		steps[i] = RecoveryStep{Name: name}
	}
	return RecoveryPlan{
		ID:          id,
		ServiceID:   svcID,
		State:       RecoveryPlanned,
		Steps:       steps,
		CurrentStep: 0,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// Advance 推进到下一步。
func (r *RecoveryPlan) Advance(now time.Time) error {
	if r.State != RecoveryPlanned && r.State != RecoveryInProgress {
		return fmt.Errorf("%w: 计划不在可推进状态", ErrRecoveryNotActive)
	}
	if r.CurrentStep >= len(r.Steps) {
		return fmt.Errorf("%w: 所有步骤已完成", ErrRecoveryComplete)
	}
	if r.State == RecoveryPlanned {
		r.State = RecoveryInProgress
		r.StartedAt = now
	}
	r.Steps[r.CurrentStep].Done = true
	r.Steps[r.CurrentStep].ExecutedAt = now
	r.CurrentStep++
	r.Version++
	r.UpdatedAt = now
	if r.CurrentStep >= len(r.Steps) {
		r.State = RecoveryCompleted
		r.CompletedAt = now
	}
	return nil
}

// Fail 标记计划失败。
func (r *RecoveryPlan) Fail(stepError string, now time.Time) error {
	if r.State == RecoveryCompleted {
		return fmt.Errorf("%w: 计划已完成不可失败", ErrRecoveryTerminal)
	}
	r.State = RecoveryFailed
	r.Steps[r.CurrentStep].Error = stepError
	r.Steps[r.CurrentStep].ExecutedAt = now
	r.CompletedAt = now
	r.Version++
	r.UpdatedAt = now
	return nil
}

// Cancel 取消计划。
func (r *RecoveryPlan) Cancel(now time.Time) error {
	if r.State == RecoveryCompleted || r.State == RecoveryFailed {
		return fmt.Errorf("%w: 计划已终结不可取消", ErrRecoveryTerminal)
	}
	r.State = RecoveryCancelled
	r.CompletedAt = now
	r.Version++
	r.UpdatedAt = now
	return nil
}

// Progress 返回进度比例 [0,1]。
func (r RecoveryPlan) Progress() float64 {
	if len(r.Steps) == 0 {
		return 1
	}
	completed := 0
	for _, step := range r.Steps {
		if step.Done {
			completed++
		}
	}
	return float64(completed) / float64(len(r.Steps))
}

// Copy 返回深拷贝。Steps 必须独立分配，否则对原计划步骤字段的本地编辑会通过共享底层数组污染所有快照与历史投影。
func (r RecoveryPlan) Copy() RecoveryPlan {
	steps := make([]RecoveryStep, len(r.Steps))
	copy(steps, r.Steps)
	return RecoveryPlan{
		ID:          r.ID,
		ServiceID:   r.ServiceID,
		State:       r.State,
		Steps:       steps,
		CurrentStep: r.CurrentStep,
		StartedAt:   r.StartedAt,
		CompletedAt: r.CompletedAt,
		Version:     r.Version,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}
