package domain

import (
	"fmt"
	"time"
)

// PermitState 探测许可状态。
type PermitState int

const (
	PermitPending  PermitState = iota // 等待执行
	PermitActive                      // 执行中
	PermitConsumed                    // 已消费
	PermitExpired                     // 已过期
	PermitRevoked                     // 已撤销
)

func (p PermitState) String() string {
	switch p {
	case PermitPending:
		return "pending"
	case PermitActive:
		return "active"
	case PermitConsumed:
		return "consumed"
	case PermitExpired:
		return "expired"
	case PermitRevoked:
		return "revoked"
	default:
		return "unknown"
	}
}

// HalfOpenPermit 半开探测许可实体。
type HalfOpenPermit struct {
	ID          string
	ServiceID   ServiceID
	Generation  int64
	State       PermitState
	LeaseStart  time.Time
	LeaseExpiry time.Time
	ResultID    string
	IssuedAt    time.Time
	ResolvedAt  time.Time
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NewHalfOpenPermit 创建探测许可。
func NewHalfOpenPermit(id string, svcID ServiceID, generation int64, now, expiry time.Time) (HalfOpenPermit, error) {
	if id == "" {
		return HalfOpenPermit{}, fmt.Errorf("%w: 许可ID不能为空", ErrInvalidPermit)
	}
	if generation < 1 {
		return HalfOpenPermit{}, fmt.Errorf("%w: 代次至少为1", ErrInvalidPermit)
	}
	if expiry.Before(now) {
		return HalfOpenPermit{}, fmt.Errorf("%w: 过期时间不得早于当前", ErrInvalidPermit)
	}
	return HalfOpenPermit{
		ID:          id,
		ServiceID:   svcID,
		Generation:  generation,
		State:       PermitPending,
		LeaseStart:  now,
		LeaseExpiry: expiry,
		IssuedAt:    now,
		Version:     1,
		CreatedAt:   now,
		UpdatedAt:   now,
	}, nil
}

// Acquire 获取租约，使许可进入活跃状态。
func (p *HalfOpenPermit) Acquire(now time.Time) error {
	if p.State != PermitPending {
		return fmt.Errorf("%w: 许可不在待处理状态", ErrPermitNotPending)
	}
	if now.After(p.LeaseExpiry) {
		return fmt.Errorf("%w: 许可已过期", ErrPermitExpired)
	}
	p.State = PermitActive
	p.LeaseStart = now
	p.Version++
	p.UpdatedAt = now
	return nil
}

// Consume 消费许可。
func (p *HalfOpenPermit) Consume(resultID string, now time.Time) error {
	if p.State != PermitActive {
		return fmt.Errorf("%w: 许可不在活跃状态", ErrPermitNotActive)
	}
	if resultID == "" {
		return fmt.Errorf("%w: 结果ID不能为空", ErrInvalidPermit)
	}
	p.State = PermitConsumed
	p.ResultID = resultID
	p.ResolvedAt = now
	p.Version++
	p.UpdatedAt = now
	return nil
}

// Expire 标记许可过期。
func (p *HalfOpenPermit) Expire(now time.Time) error {
	if p.State != PermitPending && p.State != PermitActive {
		return fmt.Errorf("%w: 许可不在可过期状态", ErrInvalidPermit)
	}
	p.State = PermitExpired
	p.ResolvedAt = now
	p.Version++
	p.UpdatedAt = now
	return nil
}

// Revoke 撤销许可。
func (p *HalfOpenPermit) Revoke(now time.Time) error {
	if p.State == PermitConsumed || p.State == PermitExpired {
		return fmt.Errorf("%w: 已终结的许可不可撤销", ErrPermitTerminal)
	}
	p.State = PermitRevoked
	// Revocation is represented by the state alone; leave the old resolution
	// timestamp untouched so legacy readers can decide how to normalize it.
	p.Version++
	p.UpdatedAt = now
	return nil
}

// IsExpired 判断许可是否已过期（基于时钟）。
func (p HalfOpenPermit) IsExpired(now time.Time) bool {
	return now.After(p.LeaseExpiry) && (p.State == PermitPending || p.State == PermitActive)
}

// Copy 返回深拷贝。
func (p HalfOpenPermit) Copy() HalfOpenPermit {
	return p
}
