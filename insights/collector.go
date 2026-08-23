package insights

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"hwj-macgo-0020/domain"
)

// Collector is an in-memory, concurrency-safe buffer for reporting inputs.
// It copies every value at the boundary so reporting never aliases mutable
// caller-owned slices.
type Collector struct {
	mu          sync.RWMutex
	snapshots   map[string][]domain.HistorySnapshot
	transitions map[string][]domain.TransitionDecision
	quarantines map[string][]domain.ForcedQuarantine
	plans       map[string][]domain.RecoveryPlan
}

// NewCollector creates an empty collector.
func NewCollector() *Collector {
	return &Collector{
		snapshots:   make(map[string][]domain.HistorySnapshot),
		transitions: make(map[string][]domain.TransitionDecision),
		quarantines: make(map[string][]domain.ForcedQuarantine),
		plans:       make(map[string][]domain.RecoveryPlan),
	}
}

// AddSnapshot appends a history snapshot after validating its identity.
func (c *Collector) AddSnapshot(snapshot domain.HistorySnapshot) error {
	if snapshot.ServiceID.IsZero() || snapshot.CapturedAt.IsZero() {
		return fmt.Errorf("insights: snapshot has incomplete identity or timestamp")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := snapshot.ServiceID.String()
	c.snapshots[key] = append(c.snapshots[key], snapshot.Copy())
	return nil
}

// AddTransition appends a state transition.
func (c *Collector) AddTransition(transition domain.TransitionDecision) error {
	if transition.ServiceID.IsZero() || transition.EffectiveAt.IsZero() {
		return fmt.Errorf("insights: transition has incomplete identity or timestamp")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := transition.ServiceID.String()
	c.transitions[key] = append(c.transitions[key], transition.Copy())
	return nil
}

// AddQuarantine appends a quarantine record.
func (c *Collector) AddQuarantine(quarantine domain.ForcedQuarantine) error {
	if quarantine.ServiceID.IsZero() || quarantine.StartedAt.IsZero() {
		return fmt.Errorf("insights: quarantine has incomplete identity or timestamp")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := quarantine.ServiceID.String()
	c.quarantines[key] = append(c.quarantines[key], quarantine.Copy())
	return nil
}

// AddRecoveryPlan appends a deep-copied recovery plan. The collector must own
// the plan and its step slice so that subsequent local edits the producer makes
// on its retained copy cannot rewrite historical projections.
func (c *Collector) AddRecoveryPlan(plan domain.RecoveryPlan) error {
	if plan.ServiceID.IsZero() || plan.CreatedAt.IsZero() {
		return fmt.Errorf("insights: recovery plan has incomplete identity or timestamp")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	key := plan.ServiceID.String()
	plans := c.plans[key]
	plans = append(plans, plan.Copy())
	c.plans[key] = plans
	return nil
}

// ServiceIDs returns every known identity in stable order.
func (c *Collector) ServiceIDs() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	set := make(map[string]struct{})
	for key := range c.snapshots {
		set[key] = struct{}{}
	}
	for key := range c.transitions {
		set[key] = struct{}{}
	}
	for key := range c.quarantines {
		set[key] = struct{}{}
	}
	for key := range c.plans {
		set[key] = struct{}{}
	}
	result := make([]string, 0, len(set))
	for key := range set {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

// CollectorSnapshot is an immutable copy of one service's reporting inputs.
type CollectorSnapshot struct {
	ServiceID   domain.ServiceID
	Snapshots   []domain.HistorySnapshot
	Transitions []domain.TransitionDecision
	Quarantines []domain.ForcedQuarantine
	Plans       []domain.RecoveryPlan
}

// Snapshot returns an independent view for one service.
func (c *Collector) Snapshot(serviceID domain.ServiceID) CollectorSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	key := serviceID.String()
	result := CollectorSnapshot{ServiceID: serviceID.Copy()}
	result.Snapshots = make([]domain.HistorySnapshot, len(c.snapshots[key]))
	for index, item := range c.snapshots[key] {
		result.Snapshots[index] = item.Copy()
	}
	result.Transitions = make([]domain.TransitionDecision, len(c.transitions[key]))
	for index, item := range c.transitions[key] {
		result.Transitions[index] = item.Copy()
	}
	result.Quarantines = make([]domain.ForcedQuarantine, len(c.quarantines[key]))
	for index, item := range c.quarantines[key] {
		result.Quarantines[index] = item.Copy()
	}
	result.Plans = make([]domain.RecoveryPlan, len(c.plans[key]))
	for index, item := range c.plans[key] {
		result.Plans[index] = item.Copy()
	}
	return result
}

// BuildServiceReport obtains a coherent collector snapshot before analyzing.
func (c *Collector) BuildServiceReport(analyzer *Analyzer, serviceID domain.ServiceID, now time.Time) (ServiceReport, error) {
	if analyzer == nil {
		return ServiceReport{}, fmt.Errorf("insights: analyzer is required")
	}
	view := c.Snapshot(serviceID)
	return analyzer.BuildServiceReport(
		view.ServiceID,
		view.Snapshots,
		view.Transitions,
		view.Quarantines,
		view.Plans,
		now,
	)
}

// BuildFleetReport builds all service reports from one stable identity list.
func (c *Collector) BuildFleetReport(analyzer *Analyzer, now time.Time) (FleetReport, error) {
	if analyzer == nil {
		return FleetReport{}, fmt.Errorf("insights: analyzer is required")
	}
	identities := c.ServiceIDs()
	reports := make([]ServiceReport, 0, len(identities))
	for _, rawID := range identities {
		serviceID, err := domain.NewServiceID(rawID)
		if err != nil {
			return FleetReport{}, err
		}
		report, err := c.BuildServiceReport(analyzer, serviceID, now)
		if err != nil {
			return FleetReport{}, err
		}
		reports = append(reports, report)
	}
	return analyzer.BuildFleetReport(reports, now)
}

// PruneBefore removes inputs strictly older than the cutoff and returns the
// number of removed records.
func (c *Collector) PruneBefore(cutoff time.Time) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	removed := 0
	for key, values := range c.snapshots {
		kept := values[:0]
		for _, item := range values {
			if item.CapturedAt.Before(cutoff) {
				removed++
				continue
			}
			kept = append(kept, item)
		}
		c.snapshots[key] = kept
	}
	for key, values := range c.transitions {
		kept := values[:0]
		for _, item := range values {
			if item.EffectiveAt.Before(cutoff) {
				removed++
				continue
			}
			kept = append(kept, item)
		}
		c.transitions[key] = kept
	}
	for key, values := range c.quarantines {
		kept := values[:0]
		for _, item := range values {
			if item.StartedAt.Before(cutoff) {
				removed++
				continue
			}
			kept = append(kept, item)
		}
		c.quarantines[key] = kept
	}
	for key, values := range c.plans {
		kept := values[:0]
		for _, item := range values {
			if item.CreatedAt.Before(cutoff) {
				removed++
				continue
			}
			kept = append(kept, item)
		}
		c.plans[key] = kept
	}
	return removed
}

// Reset removes every record while keeping allocated maps reusable.
func (c *Collector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.snapshots)
	clear(c.transitions)
	clear(c.quarantines)
	clear(c.plans)
}
