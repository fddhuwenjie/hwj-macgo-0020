package insights_test

import (
    "testing"
    "time"

    "hwj-macgo-0020/domain"
    "hwj-macgo-0020/insights"
)

func bug19Plan(t *testing.T, id string, serviceID domain.ServiceID, steps int, completed int, created time.Time) domain.RecoveryPlan {
    t.Helper()
    names := make([]string, steps)
    for index := range names { names[index] = id + "-step" }
    plan, err := domain.NewRecoveryPlan(id, serviceID, names, created)
    if err != nil { t.Fatalf("new recovery plan: %v", err) }
    for index := 0; index < completed; index++ {
        if err := plan.Advance(created.Add(time.Duration(index+1) * time.Minute)); err != nil {
            t.Fatalf("advance recovery plan: %v", err)
        }
    }
    return plan
}

func bug19Snapshot(serviceID domain.ServiceID, now time.Time) domain.HistorySnapshot {
    return domain.HistorySnapshot{
        ID: "healthy-after-replacement", ServiceID: serviceID, Generation: 7,
        State: domain.StateRecovering, RecoveryState: domain.RecoveryCompleted,
        CapturedAt: now, CreatedAt: now, UpdatedAt: now, Version: 1,
    }
}

func bug19Report(t *testing.T, serviceID domain.ServiceID, plans []domain.RecoveryPlan, now time.Time) insights.ServiceReport {
    t.Helper()
    options := insights.DefaultAnalyzerOptions()
    analyzer, err := insights.NewAnalyzer(options)
    if err != nil { t.Fatalf("new analyzer: %v", err) }
    report, err := analyzer.BuildServiceReport(serviceID,
        []domain.HistorySnapshot{bug19Snapshot(serviceID, now)}, nil, nil, plans, now)
    if err != nil { t.Fatalf("build service report: %v", err) }
    return report
}

func TestBug19TriggerReplacementUsesLatestCompletedBatchAndClosesBoundary(t *testing.T) {
    now := time.Date(2026, 8, 23, 18, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("settlement-router")
    old := bug19Plan(t, "old-batch", serviceID, 2, 1, now.Add(-2*time.Hour))
    replacement := bug19Plan(t, "replacement-batch", serviceID, 2, 2, now.Add(-time.Hour))
    report := bug19Report(t, serviceID, []domain.RecoveryPlan{old, replacement}, now)

    if report.RecoveryProgress != 1 {
        t.Errorf("latest completed batch must own progress: got %.2f want 1.00", report.RecoveryProgress)
    }
    transition, reason, err := domain.EvaluateTransition(domain.StateRecovering, domain.TransitionContext{
        RecoveryProgress: report.RecoveryProgress,
    })
    if err != nil { t.Fatalf("evaluate transition: %v", err) }
    if !transition || reason != domain.ReasonRecoveryDone {
        t.Errorf("completed boundary did not close recovery: transition=%v reason=%q", transition, reason)
    }
}

func TestBug19ControlSingleIncompleteBatchDoesNotCloseEarly(t *testing.T) {
    now := time.Date(2026, 8, 23, 18, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("inventory-router")
    incomplete := bug19Plan(t, "only-batch", serviceID, 4, 2, now.Add(-time.Hour))
    report := bug19Report(t, serviceID, []domain.RecoveryPlan{incomplete}, now)
    if report.RecoveryProgress != 0.5 {
        t.Fatalf("incomplete progress changed: got %.2f want 0.50", report.RecoveryProgress)
    }
    transition, _, err := domain.EvaluateTransition(domain.StateRecovering, domain.TransitionContext{
        RecoveryProgress: report.RecoveryProgress,
    })
    if err != nil { t.Fatalf("evaluate transition: %v", err) }
    if transition { t.Fatal("incomplete recovery closed early") }
}
