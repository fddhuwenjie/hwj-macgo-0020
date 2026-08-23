package insights_test

import (
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/insights"
)

func bug29Analyzer(t *testing.T) *insights.Analyzer {
	t.Helper()
	options := insights.DefaultAnalyzerOptions()
	options.Lookback = time.Hour
	options.BucketWidth = 15 * time.Minute
	analyzer, err := insights.NewAnalyzer(options)
	if err != nil {
		t.Fatalf("new analyzer: %v", err)
	}
	return analyzer
}

func bug29Report(t *testing.T, effectiveAt, decidedAt time.Time) insights.ServiceReport {
	t.Helper()
	now := time.Date(2026, 8, 23, 20, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("late-transition-service")
	snapshots := []domain.HistorySnapshot{
		{ID: "window-start", ServiceID: serviceID, Generation: 1, State: domain.StateClosed, CapturedAt: now.Add(-59 * time.Minute)},
		{ID: "latest", ServiceID: serviceID, Generation: 2, State: domain.StateOpen, FailureRatio: 0.1, CapturedAt: now.Add(-time.Minute)},
	}
	transitions := []domain.TransitionDecision{{
		ID: "open-transition", ServiceID: serviceID, FromState: domain.StateClosed,
		ToState: domain.StateOpen, Reason: domain.ReasonFailureRatio, Generation: 2,
		EffectiveAt: effectiveAt, DecidedAt: decidedAt,
	}}
	report, err := bug29Analyzer(t).BuildServiceReport(serviceID, snapshots, transitions, nil, nil, now)
	if err != nil {
		t.Fatalf("build report: %v", err)
	}
	return report
}

func bug29Duration(report insights.ServiceReport, state domain.State) time.Duration {
	for _, item := range report.StateDurations {
		if item.State == state {
			return item.Duration
		}
	}
	return 0
}

func bug29HasAlert(report insights.ServiceReport, code string) bool {
	for _, alert := range report.Alerts {
		if alert.Code == code {
			return true
		}
	}
	return false
}

func TestBug29TriggerLateRecordedTransitionUsesEffectiveTime(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 0, 0, 0, time.UTC)
	report := bug29Report(t, now.Add(-50*time.Minute), now.Add(-5*time.Minute))
	if got := bug29Duration(report, domain.StateOpen); got != 50*time.Minute {
		t.Errorf("late-recorded open duration = %v, want 50m from effective time", got)
	}
	if got := bug29Duration(report, domain.StateClosed); got != 10*time.Minute {
		t.Errorf("pre-open closed duration = %v, want 10m", got)
	}
	if !bug29HasAlert(report, "open_too_long") {
		t.Error("open_too_long alert missing for 50m effective open duration")
	}
}

func TestBug29ControlRealtimeTransitionKeepsDurationAndAlertBoundary(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 0, 0, 0, time.UTC)
	realtime := now.Add(-10 * time.Minute)
	report := bug29Report(t, realtime, realtime)
	if got := bug29Duration(report, domain.StateOpen); got != 10*time.Minute {
		t.Fatalf("realtime open duration = %v, want 10m", got)
	}
	if got := bug29Duration(report, domain.StateClosed); got != 50*time.Minute {
		t.Fatalf("realtime closed duration = %v, want 50m", got)
	}
	if bug29HasAlert(report, "open_too_long") {
		t.Fatal("realtime 10m open duration unexpectedly triggered open_too_long")
	}
}
