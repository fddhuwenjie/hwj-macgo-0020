package insights_test

import (
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/insights"
)

func bug07Analyzer(t *testing.T) *insights.Analyzer {
	t.Helper()
	options := insights.DefaultAnalyzerOptions()
	options.Lookback = 4 * time.Hour
	options.RecoveryGraceTime = 30 * time.Minute
	analyzer, err := insights.NewAnalyzer(options)
	if err != nil {
		t.Fatalf("new analyzer: %v", err)
	}
	return analyzer
}

func bug07Snapshot(serviceID domain.ServiceID, now time.Time) domain.HistorySnapshot {
	return domain.HistorySnapshot{ID: "latest", ServiceID: serviceID, Generation: 3,
		State: domain.StateClosed, FailureRatio: 0.02, CapturedAt: now.Add(-time.Minute)}
}

func bug07Plan(serviceID domain.ServiceID, state domain.RecoveryState, startedAt, completedAt, now time.Time) domain.RecoveryPlan {
	return domain.RecoveryPlan{ID: "recovery-3", ServiceID: serviceID, State: state,
		Steps:       []domain.RecoveryStep{{Name: "probe", Done: state == domain.RecoveryCompleted}},
		CurrentStep: 1, StartedAt: startedAt, CompletedAt: completedAt,
		Version: 3, CreatedAt: now.Add(-3 * time.Hour), UpdatedAt: completedAt}
}

func bug07DirectReport(t *testing.T, plan domain.RecoveryPlan, now time.Time) insights.ServiceReport {
	t.Helper()
	report, err := bug07Analyzer(t).BuildServiceReport(plan.ServiceID,
		[]domain.HistorySnapshot{bug07Snapshot(plan.ServiceID, now)}, nil, nil,
		[]domain.RecoveryPlan{plan}, now)
	if err != nil {
		t.Fatalf("build direct report: %v", err)
	}
	return report
}

func TestBug07TriggerCollectorPreservesCompletedPlan(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("catalog-recovery")
	plan := bug07Plan(serviceID, domain.RecoveryCompleted, now.Add(-2*time.Hour), now.Add(-time.Hour), now)
	collector := insights.NewCollector()
	if err := collector.AddSnapshot(bug07Snapshot(serviceID, now)); err != nil {
		t.Fatalf("add snapshot: %v", err)
	}
	if err := collector.AddRecoveryPlan(plan); err != nil {
		t.Fatalf("add plan: %v", err)
	}
	view := collector.Snapshot(serviceID)
	if len(view.Plans) != 1 || !view.Plans[0].CompletedAt.Equal(plan.CompletedAt) {
		t.Fatalf("collector lost completion time: got=%v want=%v", view.Plans, plan.CompletedAt)
	}
	report, err := collector.BuildServiceReport(bug07Analyzer(t), serviceID, now)
	if err != nil {
		t.Fatalf("build collected report: %v", err)
	}
	if !report.RecoveryReady {
		t.Fatal("completed plan remained blocked after its grace period")
	}
}

func TestBug07TriggerGraceStartsAtCompletion(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("checkout-recovery")
	plan := bug07Plan(serviceID, domain.RecoveryCompleted, now.Add(-2*time.Hour), now.Add(-5*time.Minute), now)
	if report := bug07DirectReport(t, plan, now); report.RecoveryReady {
		t.Fatal("plan was released before the post-completion grace period elapsed")
	}
}

func TestBug07ControlLifecycleBoundaries(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("orders-recovery")
	inProgress := bug07Plan(serviceID, domain.RecoveryInProgress, now.Add(-2*time.Hour), time.Time{}, now)
	if report := bug07DirectReport(t, inProgress, now); report.RecoveryReady {
		t.Fatal("in-progress plan was released")
	}
	report, err := bug07Analyzer(t).BuildServiceReport(serviceID,
		[]domain.HistorySnapshot{bug07Snapshot(serviceID, now)}, nil, nil, nil, now)
	if err != nil {
		t.Fatalf("build no-plan report: %v", err)
	}
	if !report.RecoveryReady {
		t.Fatal("closed service without a recovery plan remained blocked")
	}
}
