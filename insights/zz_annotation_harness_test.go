package insights_test

import (
	"strings"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/insights"
)

func bug30Snapshot(id string, serviceID domain.ServiceID, at time.Time, state domain.State, failureRatio float64) domain.HistorySnapshot {
	return domain.HistorySnapshot{
		ID:           id,
		ServiceID:    serviceID,
		Generation:   1,
		State:        state,
		TotalSamples: 10,
		FailureCount: int(failureRatio * 10),
		FailureRatio: failureRatio,
		CapturedAt:   at,
		CreatedAt:    at,
		UpdatedAt:    at,
		Version:      1,
	}
}

func bug30Analyzer(t *testing.T) *insights.Analyzer {
	t.Helper()
	analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
	if err != nil {
		t.Fatalf("new analyzer: %v", err)
	}
	return analyzer
}

func bug30Collector(t *testing.T, now time.Time) (*insights.Collector, domain.ServiceID) {
	t.Helper()
	target := domain.MustNewServiceID("Checkout-Edge")
	sibling := domain.MustNewServiceID("checkout-edge")
	foreign := domain.MustNewServiceID("billing-worker")
	collector := insights.NewCollector()
	for _, snapshot := range []domain.HistorySnapshot{
		bug30Snapshot("target-critical", target, now.Add(-5*time.Minute), domain.StateOpen, 1),
		bug30Snapshot("case-sibling-healthy", sibling, now.Add(-4*time.Minute), domain.StateClosed, 0),
		bug30Snapshot("foreign-future", foreign, now.Add(time.Hour), domain.StateClosed, 0),
	} {
		if err := collector.AddSnapshot(snapshot); err != nil {
			t.Fatalf("add snapshot %s: %v", snapshot.ID, err)
		}
	}
	return collector, target
}

func TestBug30TriggerServiceIdentityAndCollectorViewStayIsolated(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 30, 0, 0, time.UTC)
	target := domain.MustNewServiceID("Checkout-Edge")
	sibling := domain.MustNewServiceID("checkout-edge")
	if target.Equal(sibling) || target.String() == sibling.String() {
		t.Fatalf("case-sensitive identities collapsed: target=%q sibling=%q", target.String(), sibling.String())
	}
	collector, target := bug30Collector(t, now)
	view := collector.Snapshot(target)
	if len(view.Snapshots) != 1 || view.Snapshots[0].ID != "target-critical" {
		t.Fatalf("target view crossed service boundary: %#v", view.Snapshots)
	}
}

func TestBug30TriggerForeignFutureSnapshotCannotBlockAlert(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 30, 0, 0, time.UTC)
	collector, target := bug30Collector(t, now)
	report, err := collector.BuildServiceReport(bug30Analyzer(t), target, now)
	if err != nil {
		t.Fatalf("foreign service record blocked target report: %v", err)
	}
	if report.ServiceID != "Checkout-Edge" || report.SnapshotCount != 1 || report.LatestSnapshot == nil || report.LatestSnapshot.ID != "target-critical" {
		t.Fatalf("target report was contaminated: %#v", report)
	}
	foundCritical := false
	for _, alert := range report.Alerts {
		if alert.Code == "critical_risk" && alert.ServiceID == "Checkout-Edge" {
			foundCritical = true
		}
	}
	if !foundCritical {
		t.Fatalf("target critical alert missing: %#v", report.Alerts)
	}
}

func TestBug30ControlOwnFutureSnapshotStillFails(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 30, 0, 0, time.UTC)
	target := domain.MustNewServiceID("Checkout-Edge")
	collector := insights.NewCollector()
	if err := collector.AddSnapshot(bug30Snapshot("own-future", target, now.Add(time.Minute), domain.StateOpen, 1)); err != nil {
		t.Fatalf("add own future snapshot: %v", err)
	}
	_, err := collector.BuildServiceReport(bug30Analyzer(t), target, now)
	if err == nil || !strings.Contains(err.Error(), "future") {
		t.Fatalf("own future snapshot error = %v, want future validation failure", err)
	}
}
