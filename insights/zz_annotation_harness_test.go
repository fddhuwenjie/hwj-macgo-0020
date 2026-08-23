package insights_test

import (
	"math"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/insights"
)

func bug18Plan(t *testing.T, id string, serviceID domain.ServiceID, now time.Time) domain.RecoveryPlan {
	t.Helper()
	plan, err := domain.NewRecoveryPlan(id, serviceID, []string{"drain", "probe", "restore"}, now)
	if err != nil {
		t.Fatalf("new recovery plan: %v", err)
	}
	return plan
}

func bug18Snapshot(serviceID domain.ServiceID, now time.Time) domain.HistorySnapshot {
	return domain.HistorySnapshot{
		ID: "recovering-snapshot", ServiceID: serviceID, Generation: 4,
		State: domain.StateRecovering, TotalSamples: 20, FailureCount: 1,
		FailureRatio: 0.05, RecoveryState: domain.RecoveryInProgress,
		CapturedAt: now.Add(-time.Minute), CreatedAt: now.Add(-time.Minute),
		UpdatedAt: now.Add(-time.Minute), Version: 2,
	}
}

func bug18BlockedValue(t *testing.T, report insights.ServiceReport) float64 {
	t.Helper()
	for _, alert := range report.Alerts {
		if alert.Code == "recovery_blocked" {
			return alert.Value
		}
	}
	t.Fatalf("recovery_blocked alert missing: %#v", report.Alerts)
	return -1
}

func bug18Report(t *testing.T, collector *insights.Collector, serviceID domain.ServiceID, now time.Time) insights.ServiceReport {
	t.Helper()
	analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
	if err != nil {
		t.Fatalf("new analyzer: %v", err)
	}
	report, err := collector.BuildServiceReport(analyzer, serviceID, now)
	if err != nil {
		t.Fatalf("build report: %v", err)
	}
	return report
}

func TestBug18TriggerProducerEditCannotRewriteCollectedProgress(t *testing.T) {
	now := time.Date(2026, 8, 23, 18, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("fulfillment-edge")
	collector := insights.NewCollector()
	if err := collector.AddSnapshot(bug18Snapshot(serviceID, now)); err != nil {
		t.Fatal(err)
	}
	producerPlan := bug18Plan(t, "rollout-18", serviceID, now.Add(-2*time.Minute))
	if err := collector.AddRecoveryPlan(producerPlan); err != nil {
		t.Fatal(err)
	}

	before := bug18Report(t, collector, serviceID, now)
	if before.RecoveryProgress != 0 || bug18BlockedValue(t, before) != 0 {
		t.Fatalf("initial report already changed: progress=%.3f alert=%.3f", before.RecoveryProgress, bug18BlockedValue(t, before))
	}

	// This is a producer-owned preview. It must not mutate collector state.
	producerPlan.Steps[0].Done = true
	producerPlan.Steps[0].ExecutedAt = now
	producerPlan.Steps[0].Error = "preview only"

	after := bug18Report(t, collector, serviceID, now)
	view := collector.Snapshot(serviceID)
	if len(view.Plans) != 1 || view.Plans[0].Steps[0].Done || view.Plans[0].Steps[0].Error != "" ||
		after.RecoveryProgress != 0 || bug18BlockedValue(t, after) != 0 {
		t.Fatalf("producer edit rewrote collection/report: plans=%#v progress=%.3f alert=%.3f",
			view.Plans, after.RecoveryProgress, bug18BlockedValue(t, after))
	}
}

func TestBug18ControlPreAdvancedPlanKeepsLegitimateProgress(t *testing.T) {
	now := time.Date(2026, 8, 23, 18, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("inventory-edge")
	collector := insights.NewCollector()
	if err := collector.AddSnapshot(bug18Snapshot(serviceID, now)); err != nil {
		t.Fatal(err)
	}
	plan := bug18Plan(t, "control-18", serviceID, now.Add(-2*time.Minute))
	if err := plan.Advance(now.Add(-90 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := collector.AddRecoveryPlan(plan); err != nil {
		t.Fatal(err)
	}

	report := bug18Report(t, collector, serviceID, now)
	want := 1.0 / 3.0
	if math.Abs(report.RecoveryProgress-want) > 1e-9 {
		t.Fatalf("legitimate progress=%.6f, want %.6f", report.RecoveryProgress, want)
	}
	if math.Abs(bug18BlockedValue(t, report)-want) > 1e-9 {
		t.Fatalf("alert progress=%.6f, want %.6f", bug18BlockedValue(t, report), want)
	}
	view := collector.Snapshot(serviceID)
	if len(view.Plans) != 1 || len(view.Plans[0].Steps) != 3 || !view.Plans[0].Steps[0].Done || view.Plans[0].Steps[1].Done {
		t.Fatalf("legitimate step state changed: %#v", view.Plans)
	}
}
