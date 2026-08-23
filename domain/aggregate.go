package domain

import (
	"fmt"
	"time"
)

// CircuitAggregate 熔断聚合根，组合所有关联实体。
type CircuitAggregate struct {
	ServiceID    ServiceID
	Policy       CircuitPolicy
	Generation   StateGeneration
	Permits      []HalfOpenPermit
	Quarantine   *ForcedQuarantine
	RecoveryPlan *RecoveryPlan
	Samples      []ResultSample
	Transitions  []TransitionDecision
	Snapshots    []HistorySnapshot
	Version      int64
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewCircuitAggregate 创建新的熔断聚合。
func NewCircuitAggregate(policy CircuitPolicy, now time.Time) (*CircuitAggregate, error) {
	genID := fmt.Sprintf("gen-%s-1", policy.ServiceID.String())
	gen, err := NewStateGeneration(genID, policy.ServiceID, 1, now)
	if err != nil {
		return nil, err
	}
	return &CircuitAggregate{
		ServiceID:  policy.ServiceID,
		Policy:     policy,
		Generation: gen,
		Version:    1,
		CreatedAt:  now,
		UpdatedAt:  now,
	}, nil
}

// Copy 返回聚合的深拷贝。
func (a *CircuitAggregate) Copy() *CircuitAggregate {
	if a == nil {
		return nil
	}
	c := &CircuitAggregate{
		ServiceID:  a.ServiceID,
		Policy:     a.Policy.Copy(),
		Generation: a.Generation.Copy(),
		Version:    a.Version,
		CreatedAt:  a.CreatedAt,
		UpdatedAt:  a.UpdatedAt,
	}
	if a.Permits != nil {
		c.Permits = make([]HalfOpenPermit, len(a.Permits))
		for i, p := range a.Permits {
			c.Permits[i] = p.Copy()
		}
	}
	if a.Quarantine != nil {
		q := a.Quarantine.Copy()
		c.Quarantine = &q
	}
	if a.RecoveryPlan != nil {
		r := a.RecoveryPlan.Copy()
		c.RecoveryPlan = &r
	}
	if a.Samples != nil {
		c.Samples = make([]ResultSample, len(a.Samples))
		for i, s := range a.Samples {
			c.Samples[i] = s.Copy()
		}
	}
	if a.Transitions != nil {
		c.Transitions = make([]TransitionDecision, len(a.Transitions))
		for i, t := range a.Transitions {
			c.Transitions[i] = t.Copy()
		}
	}
	if a.Snapshots != nil {
		c.Snapshots = make([]HistorySnapshot, len(a.Snapshots))
		for i, s := range a.Snapshots {
			c.Snapshots[i] = s.Copy()
		}
	}
	return c
}

// ValidateInvariants 校验聚合内部所有不变量。
func (a *CircuitAggregate) ValidateInvariants(now time.Time) error {
	ctx := CrossEntityContext{
		Policy:       a.Policy,
		Generation:   a.Generation,
		Permits:      a.Permits,
		Quarantine:   a.Quarantine,
		RecoveryPlan: a.RecoveryPlan,
		Samples:      a.Samples,
		Now:          now,
	}
	return ValidateAll(ctx)
}

// BumpVersion 递增版本号并更新时间。
func (a *CircuitAggregate) BumpVersion(now time.Time) {
	a.Version++
	a.UpdatedAt = now
}

// ActivePermitCount 返回当前代次的活跃许可数。
func (a *CircuitAggregate) ActivePermitCount() int {
	count := 0
	for _, p := range a.Permits {
		if p.Generation == a.Generation.Number && (p.State == PermitPending || p.State == PermitActive) {
			count++
		}
	}
	return count
}

// CurrentState 返回当前状态。
func (a *CircuitAggregate) CurrentState() State {
	return a.Generation.State
}

// LatestTransition 返回最近一次转换决定。
func (a *CircuitAggregate) LatestTransition() *TransitionDecision {
	if len(a.Transitions) == 0 {
		return nil
	}
	t := a.Transitions[len(a.Transitions)-1].Copy()
	return &t
}

// FindPermit 按ID查找许可。
func (a *CircuitAggregate) FindPermit(id string) *HalfOpenPermit {
	for i := range a.Permits {
		if a.Permits[i].ID == id {
			p := a.Permits[i].Copy()
			return &p
		}
	}
	return nil
}

// FindSample 按ID查找样本。
func (a *CircuitAggregate) FindSample(id string) *ResultSample {
	for i := range a.Samples {
		if a.Samples[i].ID == id {
			s := a.Samples[i].Copy()
			return &s
		}
	}
	return nil
}
