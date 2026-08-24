package insights

import (
	"fmt"
	"sort"
	"time"

	"hwj-macgo-0020/domain"
)

// Analyzer creates service and fleet reports with a shared option set.
type Analyzer struct {
	options AnalyzerOptions
	alerts  AlertPolicy
}

// NewAnalyzer validates options and returns a reusable analyzer.
func NewAnalyzer(options AnalyzerOptions) (*Analyzer, error) {
	normalized, err := options.Normalized()
	if err != nil {
		return nil, err
	}
	return &Analyzer{
		options: normalized,
		alerts:  DefaultAlertPolicy(normalized),
	}, nil
}

// Options returns a copy of the normalized analyzer options.
func (a *Analyzer) Options() AnalyzerOptions {
	return a.options
}

// WithAlertPolicy replaces the alert policy after validation.
func (a *Analyzer) WithAlertPolicy(policy AlertPolicy) error {
	normalized, err := policy.Normalized()
	if err != nil {
		return err
	}
	a.alerts = normalized
	return nil
}

// BuildServiceReport analyzes one service. Records belonging to other
// services are ignored, allowing callers to pass shared history slices.
func (a *Analyzer) BuildServiceReport(
	serviceID domain.ServiceID,
	snapshots []domain.HistorySnapshot,
	transitions []domain.TransitionDecision,
	quarantines []domain.ForcedQuarantine,
	plans []domain.RecoveryPlan,
	now time.Time,
) (ServiceReport, error) {
	if serviceID.IsZero() {
		return ServiceReport{}, fmt.Errorf("insights: service id is required")
	}
	if now.IsZero() {
		return ServiceReport{}, fmt.Errorf("insights: report time is required")
	}
	windowStart := now.Add(-a.options.Lookback)
	serviceSnapshots, err := selectSnapshots(serviceID, snapshots, windowStart, now)
	if err != nil {
		return ServiceReport{}, err
	}
	serviceTransitions, err := selectTransitions(serviceID, transitions, windowStart, now)
	if err != nil {
		return ServiceReport{}, err
	}
	serviceQuarantines, err := selectQuarantines(serviceID, quarantines, windowStart, now)
	if err != nil {
		return ServiceReport{}, err
	}
	servicePlans, err := selectRecoveryPlans(serviceID, plans, windowStart, now)
	if err != nil {
		return ServiceReport{}, err
	}

	report := ServiceReport{
		ServiceID:         serviceID.String(),
		GeneratedAt:       now,
		WindowStart:       windowStart,
		SnapshotCount:     len(serviceSnapshots),
		TransitionCount:   len(serviceTransitions),
		QuarantineCount:   len(serviceQuarantines),
		RecoveryPlanCount: len(servicePlans),
		StateDurations:    stateDurations(serviceTransitions, serviceSnapshots, windowStart, now),
		TrendPoints:       buildTrendPoints(serviceSnapshots, windowStart, now, a.options.BucketWidth),
	}
	if len(serviceSnapshots) > 0 {
		latest := serviceSnapshots[len(serviceSnapshots)-1].Copy()
		report.LatestSnapshot = &latest
		report.RiskScore = latest.RiskLevel()
		report.FailureRatio = latest.FailureRatio
		report.Stale = now.Sub(latest.CapturedAt) > a.options.StaleAfter
	}
	report.AverageRisk, report.PeakRisk = riskSummary(serviceSnapshots)
	if report.LatestSnapshot == nil {
		report.RiskScore = report.PeakRisk
	}
	report.RiskBand = riskBand(report.RiskScore, a.options)
	report.TrendSlope, report.RiskVolatility = trendStatistics(report.TrendPoints)
	report.Trend = classifyTrend(report.TrendPoints, report.TrendSlope, a.options)
	report.RecoveryProgress = latestRecoveryProgress(servicePlans)
	report.RecoveryReady = recoveryReady(report, serviceQuarantines, servicePlans, now, a.options)
	report.Alerts = EvaluateAlerts(report, a.alerts)
	return report, nil
}

// BuildFleetReport summarizes reports produced with the same observation
// time. Reports are copied before sorting so caller-owned values remain intact.
func (a *Analyzer) BuildFleetReport(reports []ServiceReport, now time.Time) (FleetReport, error) {
	return buildFleetReport(reports, now, a.options)
}

func selectSnapshots(serviceID domain.ServiceID, source []domain.HistorySnapshot, start, end time.Time) ([]domain.HistorySnapshot, error) {
	result := make([]domain.HistorySnapshot, 0, len(source))
	for _, item := range source {
		if item.ServiceID.IsZero() || item.CapturedAt.IsZero() {
			return nil, fmt.Errorf("insights: snapshot has incomplete identity or timestamp")
		}
		if item.CapturedAt.After(end) {
			return nil, fmt.Errorf("insights: snapshot %q is in the future", item.ID)
		}
		if item.ServiceID.Equal(serviceID) && !item.CapturedAt.Before(start) {
			result = append(result, item.Copy())
		}
	}
	sort.SliceStable(result, func(left, right int) bool {
		if !result[left].CapturedAt.Equal(result[right].CapturedAt) {
			return result[left].CapturedAt.Before(result[right].CapturedAt)
		}
		if result[left].Generation != result[right].Generation {
			return result[left].Generation < result[right].Generation
		}
		return result[left].ID < result[right].ID
	})
	return result, nil
}

func selectTransitions(serviceID domain.ServiceID, source []domain.TransitionDecision, start, end time.Time) ([]domain.TransitionDecision, error) {
	result := make([]domain.TransitionDecision, 0, len(source))
	for _, item := range source {
		if item.ServiceID.IsZero() || item.EffectiveAt.IsZero() {
			return nil, fmt.Errorf("insights: transition has incomplete identity or timestamp")
		}
		if item.EffectiveAt.After(end) {
			return nil, fmt.Errorf("insights: transition %q is in the future", item.ID)
		}
		if item.ServiceID.Equal(serviceID) && !item.EffectiveAt.Before(start) {
			result = append(result, item.Copy())
		}
	}
	sort.SliceStable(result, func(left, right int) bool {
		if !result[left].EffectiveAt.Equal(result[right].EffectiveAt) {
			return result[left].EffectiveAt.Before(result[right].EffectiveAt)
		}
		return result[left].ID < result[right].ID
	})
	return result, nil
}

func selectQuarantines(serviceID domain.ServiceID, source []domain.ForcedQuarantine, start, end time.Time) ([]domain.ForcedQuarantine, error) {
	result := make([]domain.ForcedQuarantine, 0, len(source))
	for _, item := range source {
		if item.ServiceID.IsZero() || item.StartedAt.IsZero() {
			return nil, fmt.Errorf("insights: quarantine has incomplete identity or timestamp")
		}
		if item.StartedAt.After(end) {
			return nil, fmt.Errorf("insights: quarantine %q is in the future", item.ID)
		}
		if item.ServiceID.Equal(serviceID) && !item.StartedAt.Before(start) {
			result = append(result, item.Copy())
		}
	}
	sort.SliceStable(result, func(left, right int) bool {
		if !result[left].StartedAt.Equal(result[right].StartedAt) {
			return result[left].StartedAt.Before(result[right].StartedAt)
		}
		return result[left].ID < result[right].ID
	})
	return result, nil
}

func selectRecoveryPlans(serviceID domain.ServiceID, source []domain.RecoveryPlan, start, end time.Time) ([]domain.RecoveryPlan, error) {
	result := make([]domain.RecoveryPlan, 0, len(source))
	for _, item := range source {
		if item.ServiceID.IsZero() || item.CreatedAt.IsZero() {
			return nil, fmt.Errorf("insights: recovery plan has incomplete identity or timestamp")
		}
		if item.CreatedAt.After(end) {
			return nil, fmt.Errorf("insights: recovery plan %q is in the future", item.ID)
		}
		if item.ServiceID.Equal(serviceID) && !item.CreatedAt.Before(start) {
			result = append(result, item.Copy())
		}
	}
	sort.SliceStable(result, func(left, right int) bool {
		if !result[left].CreatedAt.Equal(result[right].CreatedAt) {
			return result[left].CreatedAt.Before(result[right].CreatedAt)
		}
		return result[left].ID < result[right].ID
	})
	return result, nil
}

func riskSummary(snapshots []domain.HistorySnapshot) (float64, int) {
	if len(snapshots) == 0 {
		return 0, 0
	}
	total := 0
	peak := 0
	for _, snapshot := range snapshots {
		risk := snapshot.RiskLevel()
		total += risk
		if risk > peak {
			peak = risk
		}
	}
	return float64(total) / float64(len(snapshots)), peak
}

func latestRecoveryProgress(plans []domain.RecoveryPlan) float64 {
	if len(plans) == 0 {
		return 0
	}
	return plans[len(plans)-1].Progress()
}

func recoveryReady(report ServiceReport, quarantines []domain.ForcedQuarantine, plans []domain.RecoveryPlan, now time.Time, options AnalyzerOptions) bool {
	if report.LatestSnapshot == nil || report.Stale || report.RiskBand >= RiskHigh {
		return false
	}
	for _, quarantine := range quarantines {
		if quarantine.State == domain.QuarantineActive || quarantine.State == domain.QuarantineExpiring {
			return false
		}
	}
	if len(plans) == 0 {
		latest := report.LatestSnapshot
		if latest.State == domain.StateHalfOpen && latest.ProbeFailure < latest.ProbeSuccess {
			ready, reason, transitionErr := domain.EvaluateTransition(latest.State, domain.TransitionContext{
				ProbeSuccess: latest.ProbeSuccess,
				ProbeFailure: latest.ProbeFailure,
			})
			if transitionErr == nil && ready && reason == domain.ReasonProbeSuccess {
				return true
			}
		}
		return latest.State == domain.StateClosed
	}
	latest := plans[len(plans)-1]
	if latest.State != domain.RecoveryCompleted {
		return false
	}
	return !latest.CompletedAt.IsZero() && now.Sub(latest.CompletedAt) >= options.RecoveryGraceTime
}
