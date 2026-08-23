package insights_test

import (
    "testing"
    "time"

    "hwj-macgo-0020/domain"
    "hwj-macgo-0020/insights"
)

func bug15Snapshot(id string, serviceID domain.ServiceID, at time.Time) domain.HistorySnapshot {
    return domain.HistorySnapshot{
        ID: id, ServiceID: serviceID, Generation: 1, State: domain.StateClosed,
        CapturedAt: at, CreatedAt: at, UpdatedAt: at, Version: 1,
    }
}

func bug15Plan(t *testing.T, serviceID domain.ServiceID, at time.Time) domain.RecoveryPlan {
    t.Helper()
    plan, err := domain.NewRecoveryPlan("restore-"+serviceID.String(), serviceID, []string{"validate", "enable"}, at.Add(-5*time.Minute))
    if err != nil { t.Fatalf("new plan: %v", err) }
    if err := plan.Advance(at.Add(-time.Minute)); err != nil { t.Fatalf("advance first: %v", err) }
    if err := plan.Advance(at); err != nil { t.Fatalf("advance final: %v", err) }
    return plan
}

func bug15Analyzer(t *testing.T) *insights.Analyzer {
    t.Helper()
    options := insights.DefaultAnalyzerOptions()
    options.RecoveryGraceTime = 30 * time.Minute
    analyzer, err := insights.NewAnalyzer(options)
    if err != nil { t.Fatalf("new analyzer: %v", err) }
    return analyzer
}

func TestBug15TriggerCompletionDoesNotBypassRecoveryGrace(t *testing.T) {
    now := time.Date(2026, 8, 23, 15, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("checkout-api")
    report, err := bug15Analyzer(t).BuildServiceReport(serviceID,
        []domain.HistorySnapshot{bug15Snapshot("healthy", serviceID, now)}, nil, nil,
        []domain.RecoveryPlan{bug15Plan(t, serviceID, now)}, now)
    if err != nil { t.Fatalf("build report: %v", err) }
    if report.RecoveryReady {
        t.Fatalf("completed plan bypassed its recovery grace window: %#v", report)
    }
}

func TestBug15ControlCompletedPlanAfterGraceRemainsReady(t *testing.T) {
    now := time.Date(2026, 8, 23, 15, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("search-api")
    plan := bug15Plan(t, serviceID, now.Add(-40*time.Minute))
    report, err := bug15Analyzer(t).BuildServiceReport(serviceID,
        []domain.HistorySnapshot{bug15Snapshot("healthy", serviceID, now)}, nil, nil,
        []domain.RecoveryPlan{plan}, now)
    if err != nil { t.Fatalf("build report: %v", err) }
    if !report.RecoveryReady {
        t.Fatalf("plan completed beyond grace was not ready: %#v", report)
    }
}
