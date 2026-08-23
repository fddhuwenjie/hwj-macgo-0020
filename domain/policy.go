package domain

import (
	"fmt"
	"time"
)

// CircuitPolicy 熔断策略聚合根，定义阈值和窗口参数。
type CircuitPolicy struct {
	ServiceID        ServiceID
	Version          int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	FailureRatio     float64
	MinSamples       int
	HalfOpenLimit    int
	Cooldown         time.Duration
	ProbeTimeout     time.Duration
	QuarantineWindow time.Duration
}

// NewCircuitPolicy 创建熔断策略，校验参数合法性。
func NewCircuitPolicy(serviceID string, failureRatio float64, minSamples, halfOpenLimit int, cooldown, probeTimeout time.Duration, quarantineWindow time.Duration) (CircuitPolicy, error) {
	svcID, err := NewServiceID(serviceID)
	if err != nil {
		return CircuitPolicy{}, err
	}
	if failureRatio <= 0 || failureRatio > 1 {
		return CircuitPolicy{}, fmt.Errorf("%w: 失败比例须在(0,1]", ErrInvalidPolicy)
	}
	if minSamples < 1 {
		return CircuitPolicy{}, fmt.Errorf("%w: 最小样本数至少为1", ErrInvalidPolicy)
	}
	if halfOpenLimit < 1 {
		return CircuitPolicy{}, fmt.Errorf("%w: 半开探测上限至少为1", ErrInvalidPolicy)
	}
	if cooldown <= 0 {
		return CircuitPolicy{}, fmt.Errorf("%w: 冷却时间必须为正", ErrInvalidPolicy)
	}
	if probeTimeout <= 0 {
		return CircuitPolicy{}, fmt.Errorf("%w: 探测超时必须为正", ErrInvalidPolicy)
	}
	if quarantineWindow <= 0 {
		return CircuitPolicy{}, fmt.Errorf("%w: 隔离窗口必须为正", ErrInvalidPolicy)
	}
	now := time.Now()
	return CircuitPolicy{
		ServiceID:        svcID,
		Version:          1,
		CreatedAt:        now,
		UpdatedAt:        now,
		FailureRatio:     failureRatio,
		MinSamples:       minSamples,
		HalfOpenLimit:    halfOpenLimit,
		Cooldown:         cooldown,
		ProbeTimeout:     probeTimeout,
		QuarantineWindow: quarantineWindow,
	}, nil
}

// Copy 返回深拷贝。
func (p CircuitPolicy) Copy() CircuitPolicy {
	return p
}

// ValidateForGeneration 校验策略参数对指定代次是否有效。
func (p CircuitPolicy) ValidateForGeneration(gen StateGeneration) error {
	if !p.ServiceID.Equal(gen.ServiceID) {
		return fmt.Errorf("%w: 策略与服务不匹配", ErrPolicyMismatch)
	}
	return nil
}
