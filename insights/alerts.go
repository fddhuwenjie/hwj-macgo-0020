package insights

import (
	"fmt"
	"math"
	"time"

	"hwj-macgo-0020/domain"
)

// AlertPolicy controls deterministic alert generation.
type AlertPolicy struct {
	HighFailureRatio        float64
	CriticalRisk            int
	HighVolatility          float64
	WorseningSlope          float64
	PersistentRisk          float64
	PersistentWindows       int
	MaxOpenDuration         time.Duration
	MaxWaitingDuration      time.Duration
	StaleSeverity           AlertSeverity
	RecoveryBlockedSeverity AlertSeverity
}

// DefaultAlertPolicy derives sensible alert thresholds from analyzer options.
func DefaultAlertPolicy(options AnalyzerOptions) AlertPolicy {
	return AlertPolicy{
		HighFailureRatio:        0.50,
		CriticalRisk:            options.CriticalRisk,
		HighVolatility:          20,
		WorseningSlope:          math.Max(options.StableSlope*2, 3),
		PersistentRisk:          float64(options.HighRisk),
		PersistentWindows:       3,
		MaxOpenDuration:         30 * time.Minute,
		MaxWaitingDuration:      time.Hour,
		StaleSeverity:           SeverityWarning,
		RecoveryBlockedSeverity: SeverityWarning,
	}
}

// Normalized validates an alert policy and fills duration defaults.
func (p AlertPolicy) Normalized() (AlertPolicy, error) {
	if p.HighFailureRatio == 0 {
		p.HighFailureRatio = 0.50
	}
	if p.CriticalRisk == 0 {
		p.CriticalRisk = 75
	}
	if p.HighVolatility == 0 {
		p.HighVolatility = 20
	}
	if p.WorseningSlope == 0 {
		p.WorseningSlope = 3
	}
	if p.PersistentRisk == 0 {
		p.PersistentRisk = 50
	}
	if p.PersistentWindows == 0 {
		p.PersistentWindows = 3
	}
	if p.MaxOpenDuration == 0 {
		p.MaxOpenDuration = 30 * time.Minute
	}
	if p.MaxWaitingDuration == 0 {
		p.MaxWaitingDuration = time.Hour
	}
	if p.HighFailureRatio < 0 || p.HighFailureRatio > 1 {
		return AlertPolicy{}, fmt.Errorf("insights: high failure ratio must be within 0..1")
	}
	if p.CriticalRisk < 1 || p.CriticalRisk > 100 {
		return AlertPolicy{}, fmt.Errorf("insights: critical risk must be within 1..100")
	}
	if p.HighVolatility < 0 || p.WorseningSlope < 0 {
		return AlertPolicy{}, fmt.Errorf("insights: trend thresholds must not be negative")
	}
	if p.PersistentRisk < 0 || p.PersistentRisk > 100 || p.PersistentWindows < 1 {
		return AlertPolicy{}, fmt.Errorf("insights: persistent risk policy is invalid")
	}
	if p.MaxOpenDuration < 0 || p.MaxWaitingDuration < 0 {
		return AlertPolicy{}, fmt.Errorf("insights: state durations must not be negative")
	}
	if p.StaleSeverity < SeverityInfo || p.StaleSeverity > SeverityCritical {
		return AlertPolicy{}, fmt.Errorf("insights: stale severity is invalid")
	}
	if p.RecoveryBlockedSeverity < SeverityInfo || p.RecoveryBlockedSeverity > SeverityCritical {
		return AlertPolicy{}, fmt.Errorf("insights: recovery severity is invalid")
	}
	return p, nil
}

// EvaluateAlerts generates findings in deterministic severity/code order.
func EvaluateAlerts(report ServiceReport, policy AlertPolicy) []Alert {
	normalized, err := policy.Normalized()
	if err != nil {
		return []Alert{}
	}
	alerts := make([]Alert, 0, 8)
	if report.RiskScore >= normalized.CriticalRisk {
		alerts = append(alerts, newAlert(
			"critical_risk",
			report,
			SeverityCritical,
			"当前风险分数达到严重阈值",
			float64(report.RiskScore),
			float64(normalized.CriticalRisk),
		))
	}
	if report.FailureRatio >= normalized.HighFailureRatio {
		severity := SeverityWarning
		if report.FailureRatio >= math.Min(1, normalized.HighFailureRatio+0.25) {
			severity = SeverityCritical
		}
		alerts = append(alerts, newAlert(
			"high_failure_ratio",
			report,
			severity,
			"当前失败比例持续偏高",
			report.FailureRatio,
			normalized.HighFailureRatio,
		))
	}
	if report.Trend == TrendWorsening && report.TrendSlope >= normalized.WorseningSlope {
		alerts = append(alerts, newAlert(
			"risk_worsening",
			report,
			SeverityWarning,
			"风险趋势正在快速恶化",
			report.TrendSlope,
			normalized.WorseningSlope,
		))
	}
	if report.RiskVolatility >= normalized.HighVolatility {
		alerts = append(alerts, newAlert(
			"risk_volatile",
			report,
			SeverityWarning,
			"风险在相邻时间窗口之间波动过大",
			report.RiskVolatility,
			normalized.HighVolatility,
		))
	}
	smoothed := MovingAverage(report.TrendPoints, normalized.PersistentWindows)
	persistent := ConsecutiveRiskWindows(smoothed, normalized.PersistentRisk)
	if persistent >= normalized.PersistentWindows {
		alerts = append(alerts, newAlert(
			"persistent_high_risk",
			report,
			SeverityCritical,
			"风险连续多个窗口保持高位",
			float64(persistent),
			float64(normalized.PersistentWindows),
		))
	}
	if report.Stale {
		alerts = append(alerts, newAlert(
			"history_stale",
			report,
			normalized.StaleSeverity,
			"最近历史快照已经过期",
			1,
			0,
		))
	}
	if report.LatestSnapshot != nil && !report.RecoveryReady && report.LatestSnapshot.State == domain.StateRecovering {
		alerts = append(alerts, newAlert(
			"recovery_blocked",
			report,
			normalized.RecoveryBlockedSeverity,
			"服务仍处于恢复状态且尚未满足放行条件",
			report.RecoveryProgress,
			1,
		))
	}
	for _, duration := range report.StateDurations {
		switch {
		case duration.State == domain.StateOpen && duration.Duration >= normalized.MaxOpenDuration:
			alerts = append(alerts, newAlert(
				"open_too_long",
				report,
				SeverityCritical,
				"服务保持打开状态的时间过长",
				duration.Duration.Seconds(),
				normalized.MaxOpenDuration.Seconds(),
			))
		case duration.State == domain.StateWaiting && duration.Duration >= normalized.MaxWaitingDuration:
			alerts = append(alerts, newAlert(
				"waiting_too_long",
				report,
				SeverityWarning,
				"服务在冷却等待状态停留过久",
				duration.Duration.Seconds(),
				normalized.MaxWaitingDuration.Seconds(),
			))
		}
	}
	alerts = deduplicateAlerts(alerts)
	sortAlerts(alerts)
	return alerts
}

func newAlert(code string, report ServiceReport, severity AlertSeverity, summary string, value, threshold float64) Alert {
	return Alert{
		Code:       code,
		ServiceID:  report.ServiceID,
		Severity:   severity,
		Summary:    summary,
		ObservedAt: report.GeneratedAt,
		Value:      value,
		Threshold:  threshold,
	}
}

func deduplicateAlerts(alerts []Alert) []Alert {
	result := make([]Alert, 0, len(alerts))
	seen := make(map[string]struct{}, len(alerts))
	for _, alert := range alerts {
		key := alert.ServiceID + "\x00" + alert.Code
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, alert)
	}
	return result
}
