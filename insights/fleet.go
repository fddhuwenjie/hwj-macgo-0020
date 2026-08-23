package insights

import (
	"fmt"
	"sort"
	"time"
)

func buildFleetReport(reports []ServiceReport, now time.Time, options AnalyzerOptions) (FleetReport, error) {
	if now.IsZero() {
		return FleetReport{}, fmt.Errorf("insights: fleet report time is required")
	}
	result := FleetReport{
		GeneratedAt: now,
		BandCounts: map[string]int{
			RiskHealthy.String():  0,
			RiskElevated.String(): 0,
			RiskHigh.String():     0,
			RiskCritical.String(): 0,
		},
		StateCounts: make(map[string]int),
		TopServices: []ServiceReport{},
		Alerts:      []Alert{},
	}
	if len(reports) == 0 {
		return result, nil
	}
	seen := make(map[string]struct{}, len(reports))
	ordered := make([]ServiceReport, 0, len(reports))
	riskTotal := 0
	for _, original := range reports {
		report := original.Copy()
		if report.ServiceID == "" {
			return FleetReport{}, fmt.Errorf("insights: fleet report contains an empty service id")
		}
		if _, exists := seen[report.ServiceID]; exists {
			return FleetReport{}, fmt.Errorf("insights: duplicate service report %q", report.ServiceID)
		}
		if report.GeneratedAt.After(now) {
			return FleetReport{}, fmt.Errorf("insights: service report %q is in the future", report.ServiceID)
		}
		seen[report.ServiceID] = struct{}{}
		ordered = append(ordered, report)
		riskTotal += report.RiskScore
		if report.RiskScore > result.MaximumRisk {
			result.MaximumRisk = report.RiskScore
		}
		result.BandCounts[report.RiskBand.String()]++
		if report.LatestSnapshot != nil {
			result.StateCounts[report.LatestSnapshot.State.String()]++
		} else {
			result.StateCounts["unknown"]++
		}
		if report.RecoveryReady {
			result.RecoveryReadyCount++
		}
		if report.Stale {
			result.StaleCount++
		}
		result.Alerts = append(result.Alerts, report.Alerts...)
	}
	result.ServiceCount = len(ordered)
	result.AverageRisk = float64(riskTotal) / float64(len(ordered))
	sort.SliceStable(ordered, func(left, right int) bool {
		if ordered[left].RiskScore != ordered[right].RiskScore {
			return ordered[left].RiskScore > ordered[right].RiskScore
		}
		if ordered[left].Trend != ordered[right].Trend {
			return ordered[left].Trend > ordered[right].Trend
		}
		return ordered[left].ServiceID < ordered[right].ServiceID
	})
	limit := options.TopServiceLimit
	if limit > len(ordered) {
		limit = len(ordered)
	}
	result.TopServices = make([]ServiceReport, limit)
	for index := 0; index < limit; index++ {
		result.TopServices[index] = ordered[index].Copy()
	}
	result.Alerts = deduplicateAlerts(result.Alerts)
	sortAlerts(result.Alerts)
	return result, nil
}

// FleetDelta compares a current fleet report with an older one.
type FleetDelta struct {
	From                time.Time `json:"from"`
	To                  time.Time `json:"to"`
	ServiceCountChange  int       `json:"service_count_change"`
	AverageRiskChange   float64   `json:"average_risk_change"`
	MaximumRiskChange   int       `json:"maximum_risk_change"`
	CriticalCountChange int       `json:"critical_count_change"`
	RecoveryReadyChange int       `json:"recovery_ready_change"`
	StaleCountChange    int       `json:"stale_count_change"`
}

// CompareFleetReports returns directional changes from previous to current.
func CompareFleetReports(previous, current FleetReport) (FleetDelta, error) {
	if previous.GeneratedAt.IsZero() || current.GeneratedAt.IsZero() {
		return FleetDelta{}, fmt.Errorf("insights: both fleet reports need timestamps")
	}
	if current.GeneratedAt.Before(previous.GeneratedAt) {
		return FleetDelta{}, fmt.Errorf("insights: current report predates previous report")
	}
	return FleetDelta{
		From:                previous.GeneratedAt,
		To:                  current.GeneratedAt,
		ServiceCountChange:  current.ServiceCount - previous.ServiceCount,
		AverageRiskChange:   current.AverageRisk - previous.AverageRisk,
		MaximumRiskChange:   current.MaximumRisk - previous.MaximumRisk,
		CriticalCountChange: current.BandCounts[RiskCritical.String()] - previous.BandCounts[RiskCritical.String()],
		RecoveryReadyChange: current.RecoveryReadyCount - previous.RecoveryReadyCount,
		StaleCountChange:    current.StaleCount - previous.StaleCount,
	}, nil
}

// ServicesByBand returns independent reports in stable service-id order.
func ServicesByBand(reports []ServiceReport, band RiskBand) []ServiceReport {
	result := make([]ServiceReport, 0)
	for _, report := range reports {
		if report.RiskBand == band {
			result = append(result, report.Copy())
		}
	}
	sort.Slice(result, func(left, right int) bool {
		return result[left].ServiceID < result[right].ServiceID
	})
	return result
}

// ServicesNeedingAttention returns high-risk, stale, or actively alerting
// services, ordered by urgency and identity.
func ServicesNeedingAttention(reports []ServiceReport) []ServiceReport {
	result := make([]ServiceReport, 0)
	for _, report := range reports {
		if report.RiskBand >= RiskHigh || report.Stale || len(report.Alerts) > 0 {
			result = append(result, report.Copy())
		}
	}
	sort.SliceStable(result, func(left, right int) bool {
		leftSeverity := highestSeverity(result[left].Alerts)
		rightSeverity := highestSeverity(result[right].Alerts)
		if leftSeverity != rightSeverity {
			return leftSeverity > rightSeverity
		}
		if result[left].RiskScore != result[right].RiskScore {
			return result[left].RiskScore > result[right].RiskScore
		}
		return result[left].ServiceID < result[right].ServiceID
	})
	return result
}

func highestSeverity(alerts []Alert) AlertSeverity {
	severity := SeverityInfo
	for _, alert := range alerts {
		if alert.Severity > severity {
			severity = alert.Severity
		}
	}
	return severity
}
