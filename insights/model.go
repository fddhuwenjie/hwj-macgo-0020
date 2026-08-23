// Package insights builds deterministic operational reports from circuit
// breaker history. It is intentionally read-only: callers provide domain
// snapshots and events, and the package never mutates or persists them.
package insights

import (
	"fmt"
	"sort"
	"time"

	"hwj-macgo-0020/domain"
)

// RiskBand is a coarse-grained operational risk classification.
type RiskBand int

const (
	RiskHealthy RiskBand = iota
	RiskElevated
	RiskHigh
	RiskCritical
)

// String returns the stable wire representation of a risk band.
func (b RiskBand) String() string {
	switch b {
	case RiskHealthy:
		return "healthy"
	case RiskElevated:
		return "elevated"
	case RiskHigh:
		return "high"
	case RiskCritical:
		return "critical"
	default:
		return "unknown"
	}
}

// TrendDirection describes the recent movement of a risk series.
type TrendDirection int

const (
	TrendStable TrendDirection = iota
	TrendImproving
	TrendWorsening
)

// String returns the stable wire representation of a trend direction.
func (d TrendDirection) String() string {
	switch d {
	case TrendStable:
		return "stable"
	case TrendImproving:
		return "improving"
	case TrendWorsening:
		return "worsening"
	default:
		return "unknown"
	}
}

// AlertSeverity orders alerts from informational to urgent.
type AlertSeverity int

const (
	SeverityInfo AlertSeverity = iota
	SeverityWarning
	SeverityCritical
)

// String returns the stable wire representation of a severity.
func (s AlertSeverity) String() string {
	switch s {
	case SeverityInfo:
		return "info"
	case SeverityWarning:
		return "warning"
	case SeverityCritical:
		return "critical"
	default:
		return "unknown"
	}
}

// AnalyzerOptions controls time windows and risk thresholds.
type AnalyzerOptions struct {
	Lookback          time.Duration
	BucketWidth       time.Duration
	StableSlope       float64
	ElevatedRisk      int
	HighRisk          int
	CriticalRisk      int
	TopServiceLimit   int
	MinTrendPoints    int
	StaleAfter        time.Duration
	RecoveryGraceTime time.Duration
}

// DefaultAnalyzerOptions returns conservative defaults suitable for offline
// history inspection.
func DefaultAnalyzerOptions() AnalyzerOptions {
	return AnalyzerOptions{
		Lookback:          24 * time.Hour,
		BucketWidth:       time.Hour,
		StableSlope:       1.5,
		ElevatedRisk:      25,
		HighRisk:          50,
		CriticalRisk:      75,
		TopServiceLimit:   10,
		MinTrendPoints:    3,
		StaleAfter:        6 * time.Hour,
		RecoveryGraceTime: 30 * time.Minute,
	}
}

// Normalized fills zero values and validates threshold ordering.
func (o AnalyzerOptions) Normalized() (AnalyzerOptions, error) {
	defaults := DefaultAnalyzerOptions()
	if o.Lookback == 0 {
		o.Lookback = defaults.Lookback
	}
	if o.BucketWidth == 0 {
		o.BucketWidth = defaults.BucketWidth
	}
	if o.StableSlope == 0 {
		o.StableSlope = defaults.StableSlope
	}
	if o.ElevatedRisk == 0 {
		o.ElevatedRisk = defaults.ElevatedRisk
	}
	if o.HighRisk == 0 {
		o.HighRisk = defaults.HighRisk
	}
	if o.CriticalRisk == 0 {
		o.CriticalRisk = defaults.CriticalRisk
	}
	if o.TopServiceLimit == 0 {
		o.TopServiceLimit = defaults.TopServiceLimit
	}
	if o.MinTrendPoints == 0 {
		o.MinTrendPoints = defaults.MinTrendPoints
	}
	if o.StaleAfter == 0 {
		o.StaleAfter = defaults.StaleAfter
	}
	if o.RecoveryGraceTime == 0 {
		o.RecoveryGraceTime = defaults.RecoveryGraceTime
	}
	if o.Lookback < 0 || o.BucketWidth < 0 || o.StaleAfter < 0 || o.RecoveryGraceTime < 0 {
		return AnalyzerOptions{}, fmt.Errorf("insights: durations must not be negative")
	}
	if o.BucketWidth > o.Lookback {
		return AnalyzerOptions{}, fmt.Errorf("insights: bucket width exceeds lookback")
	}
	if o.StableSlope < 0 {
		return AnalyzerOptions{}, fmt.Errorf("insights: stable slope must not be negative")
	}
	if o.ElevatedRisk < 1 || o.CriticalRisk > 100 || o.ElevatedRisk >= o.HighRisk || o.HighRisk >= o.CriticalRisk {
		return AnalyzerOptions{}, fmt.Errorf("insights: risk thresholds must be ordered within 1..100")
	}
	if o.TopServiceLimit < 1 {
		return AnalyzerOptions{}, fmt.Errorf("insights: top service limit must be positive")
	}
	if o.MinTrendPoints < 2 {
		return AnalyzerOptions{}, fmt.Errorf("insights: minimum trend points must be at least two")
	}
	return o, nil
}

// TrendPoint summarizes snapshots in one time bucket.
type TrendPoint struct {
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	Samples      int       `json:"samples"`
	AverageRisk  float64   `json:"average_risk"`
	MaximumRisk  int       `json:"maximum_risk"`
	FailureRatio float64   `json:"failure_ratio"`
}

// StateDuration records how long a service remained in a state.
type StateDuration struct {
	State    domain.State  `json:"state"`
	Duration time.Duration `json:"duration"`
}

// Alert is a deterministic finding generated from a service report.
type Alert struct {
	Code       string        `json:"code"`
	ServiceID  string        `json:"service_id"`
	Severity   AlertSeverity `json:"severity"`
	Summary    string        `json:"summary"`
	ObservedAt time.Time     `json:"observed_at"`
	Value      float64       `json:"value"`
	Threshold  float64       `json:"threshold"`
}

// ServiceReport is the read-only operational view for one service.
type ServiceReport struct {
	ServiceID         string                  `json:"service_id"`
	GeneratedAt       time.Time               `json:"generated_at"`
	WindowStart       time.Time               `json:"window_start"`
	LatestSnapshot    *domain.HistorySnapshot `json:"latest_snapshot,omitempty"`
	SnapshotCount     int                     `json:"snapshot_count"`
	TransitionCount   int                     `json:"transition_count"`
	QuarantineCount   int                     `json:"quarantine_count"`
	RecoveryPlanCount int                     `json:"recovery_plan_count"`
	RiskScore         int                     `json:"risk_score"`
	AverageRisk       float64                 `json:"average_risk"`
	PeakRisk          int                     `json:"peak_risk"`
	RiskBand          RiskBand                `json:"risk_band"`
	Trend             TrendDirection          `json:"trend"`
	TrendSlope        float64                 `json:"trend_slope"`
	RiskVolatility    float64                 `json:"risk_volatility"`
	FailureRatio      float64                 `json:"failure_ratio"`
	RecoveryProgress  float64                 `json:"recovery_progress"`
	RecoveryReady     bool                    `json:"recovery_ready"`
	Stale             bool                    `json:"stale"`
	StateDurations    []StateDuration         `json:"state_durations"`
	TrendPoints       []TrendPoint            `json:"trend_points"`
	Alerts            []Alert                 `json:"alerts"`
}

// Copy returns an independent report value.
func (r ServiceReport) Copy() ServiceReport {
	copyReport := r
	if r.LatestSnapshot != nil {
		snapshot := r.LatestSnapshot.Copy()
		copyReport.LatestSnapshot = &snapshot
	}
	copyReport.StateDurations = append([]StateDuration(nil), r.StateDurations...)
	copyReport.TrendPoints = append([]TrendPoint(nil), r.TrendPoints...)
	copyReport.Alerts = append([]Alert(nil), r.Alerts...)
	return copyReport
}

// FleetReport summarizes multiple service reports.
type FleetReport struct {
	GeneratedAt        time.Time       `json:"generated_at"`
	ServiceCount       int             `json:"service_count"`
	AverageRisk        float64         `json:"average_risk"`
	MaximumRisk        int             `json:"maximum_risk"`
	RecoveryReadyCount int             `json:"recovery_ready_count"`
	StaleCount         int             `json:"stale_count"`
	BandCounts         map[string]int  `json:"band_counts"`
	StateCounts        map[string]int  `json:"state_counts"`
	TopServices        []ServiceReport `json:"top_services"`
	Alerts             []Alert         `json:"alerts"`
}

// Copy returns an independent fleet report.
func (r FleetReport) Copy() FleetReport {
	copyReport := r
	copyReport.BandCounts = copyStringIntMap(r.BandCounts)
	copyReport.StateCounts = copyStringIntMap(r.StateCounts)
	copyReport.TopServices = make([]ServiceReport, len(r.TopServices))
	for index, report := range r.TopServices {
		copyReport.TopServices[index] = report.Copy()
	}
	copyReport.Alerts = append([]Alert(nil), r.Alerts...)
	return copyReport
}

func copyStringIntMap(source map[string]int) map[string]int {
	result := make(map[string]int, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func riskBand(score int, options AnalyzerOptions) RiskBand {
	switch {
	case score >= options.CriticalRisk:
		return RiskCritical
	case score >= options.HighRisk:
		return RiskHigh
	case score >= options.ElevatedRisk:
		return RiskElevated
	default:
		return RiskHealthy
	}
}

func sortAlerts(alerts []Alert) {
	sort.SliceStable(alerts, func(left, right int) bool {
		if alerts[left].Severity != alerts[right].Severity {
			return alerts[left].Severity > alerts[right].Severity
		}
		if !alerts[left].ObservedAt.Equal(alerts[right].ObservedAt) {
			return alerts[left].ObservedAt.After(alerts[right].ObservedAt)
		}
		if alerts[left].ServiceID != alerts[right].ServiceID {
			return alerts[left].ServiceID < alerts[right].ServiceID
		}
		return alerts[left].Code < alerts[right].Code
	})
}
