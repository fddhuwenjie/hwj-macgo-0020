package insights_test

import (
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/insights"
)

func bug14Report(id string, risk int, state domain.State, capturedAt time.Time) insights.ServiceReport {
	svc := domain.MustNewServiceID(id)
	snapshot := domain.HistorySnapshot{
		ID: id + "-snapshot", ServiceID: svc, Generation: 3, State: state,
		FailureRatio: float64(risk) / 100, CapturedAt: capturedAt,
		CreatedAt: capturedAt, UpdatedAt: capturedAt, Version: 1,
	}
	return insights.ServiceReport{
		ServiceID: id, GeneratedAt: capturedAt, LatestSnapshot: &snapshot,
		RiskScore: risk, RiskBand: insights.RiskHigh,
		Alerts: []insights.Alert{{Code: "risk", ServiceID: id, Severity: insights.SeverityCritical, ObservedAt: capturedAt}},
	}
}

func TestBug14TriggerFleetSnapshotDoesNotAliasReusableInput(t *testing.T) {
	now := time.Date(2026, 8, 23, 15, 0, 0, 0, time.UTC)
	analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
	if err != nil { t.Fatal(err) }
	input := []insights.ServiceReport{bug14Report("gateway-a", 85, domain.StateOpen, now)}
	fleet, err := analyzer.BuildFleetReport(input, now)
	if err != nil { t.Fatal(err) }
	if len(fleet.TopServices) != 1 || fleet.TopServices[0].LatestSnapshot == nil { t.Fatalf("unexpected fleet: %#v", fleet) }

	// The polling loop reuses its source object for the next collection cycle.
	input[0].LatestSnapshot.State = domain.StateClosed
	input[0].LatestSnapshot.FailureRatio = 0
	input[0].Alerts[0].Code = "healthy"
	if got := fleet.TopServices[0].LatestSnapshot.State; got != domain.StateOpen {
		t.Fatalf("published fleet snapshot changed after input reuse: got %s, want open", got)
	}
	if got := fleet.TopServices[0].Alerts[0].Code; got != "risk" {
		t.Fatalf("published alert changed after input reuse: got %q, want risk", got)
	}
}

func TestBug14ControlFleetWithoutNestedSnapshotKeepsOrdering(t *testing.T) {
	now := time.Date(2026, 8, 23, 15, 0, 0, 0, time.UTC)
	analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
	if err != nil { t.Fatal(err) }
	reports := []insights.ServiceReport{
		{ServiceID: "worker-b", GeneratedAt: now, RiskScore: 50, RiskBand: insights.RiskHigh},
		{ServiceID: "worker-a", GeneratedAt: now, RiskScore: 50, RiskBand: insights.RiskHigh},
	}
	fleet, err := analyzer.BuildFleetReport(reports, now)
	if err != nil { t.Fatal(err) }
	if fleet.ServiceCount != 2 || len(fleet.TopServices) != 2 { t.Fatalf("unexpected fleet counts: %#v", fleet) }
	if fleet.TopServices[0].ServiceID != "worker-a" || fleet.TopServices[1].ServiceID != "worker-b" {
		t.Fatalf("stable ordering changed: %#v", fleet.TopServices)
	}
}
