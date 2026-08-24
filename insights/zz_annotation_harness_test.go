package insights_test

import (
    "testing"
    "time"

    "hwj-macgo-0020/domain"
    "hwj-macgo-0020/insights"
)

func bug23ServiceID(t *testing.T, raw string) domain.ServiceID {
    t.Helper()
    serviceID, err := domain.NewServiceID(raw)
    if err != nil {
        t.Fatalf("new service id: %v", err)
    }
    return serviceID
}

func bug23Analyzer(t *testing.T) *insights.Analyzer {
    t.Helper()
    analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
    if err != nil {
        t.Fatalf("new analyzer: %v", err)
    }
    return analyzer
}

func TestBug23TriggerFailedProbesRemainFailuresAcrossDecisionAndReport(t *testing.T) {
    now := time.Date(2026, 8, 23, 19, 0, 0, 0, time.UTC)
    serviceID := bug23ServiceID(t, "payments-half-open")
    generation, err := domain.NewStateGeneration("gen-payments-4", serviceID, 4, now.Add(-time.Minute))
    if err != nil {
        t.Fatalf("new generation: %v", err)
    }
    generation.State = domain.StateHalfOpen
    for index := 0; index < 3; index++ {
        generation.RecordProbeResult(domain.OutcomeFailure, now.Add(time.Duration(index)*time.Second))
    }

    if generation.ProbeFailure != 3 || generation.ProbeSuccess != 0 || generation.ConsecFailures != 3 {
        t.Errorf("failed probes lost their identity: success=%d failure=%d consecutive=%d",
            generation.ProbeSuccess, generation.ProbeFailure, generation.ConsecFailures)
    }
    shouldTransition, reason, err := domain.EvaluateTransition(domain.StateHalfOpen, domain.TransitionContext{
        ProbeSuccess: generation.ProbeSuccess,
        ProbeFailure: generation.ProbeFailure,
    })
    if err != nil {
        t.Fatalf("evaluate transition: %v", err)
    }
    if !shouldTransition || reason != domain.ReasonProbeFailure {
        t.Errorf("failed probes selected transition=%v reason=%q, want probe failure", shouldTransition, reason)
    }

    snapshot, err := domain.NewHistorySnapshot(
        "snap-payments-failed-probes", serviceID, generation, "", domain.RecoveryPlanned, now,
    )
    if err != nil {
        t.Fatalf("new snapshot: %v", err)
    }
    report, err := bug23Analyzer(t).BuildServiceReport(serviceID, []domain.HistorySnapshot{snapshot}, nil, nil, nil, now)
    if err != nil {
        t.Fatalf("build report: %v", err)
    }
    if report.LatestSnapshot == nil || report.LatestSnapshot.ProbeFailure != 3 || report.LatestSnapshot.ProbeSuccess != 0 {
        t.Errorf("risk view projected the wrong probe counters: %#v", report.LatestSnapshot)
    }
    if report.RecoveryReady {
        t.Fatalf("risk view released traffic after three failed half-open probes")
    }
}

func TestBug23ControlHealthyClosedServiceRemainsRecoveryReady(t *testing.T) {
    now := time.Date(2026, 8, 23, 19, 0, 0, 0, time.UTC)
    serviceID := bug23ServiceID(t, "catalog-healthy")
    generation, err := domain.NewStateGeneration("gen-catalog-1", serviceID, 1, now.Add(-time.Minute))
    if err != nil {
        t.Fatalf("new generation: %v", err)
    }
    generation.RecordSuccess(now)
    snapshot, err := domain.NewHistorySnapshot(
        "snap-catalog-healthy", serviceID, generation, "", domain.RecoveryPlanned, now,
    )
    if err != nil {
        t.Fatalf("new snapshot: %v", err)
    }
    report, err := bug23Analyzer(t).BuildServiceReport(serviceID, []domain.HistorySnapshot{snapshot}, nil, nil, nil, now)
    if err != nil {
        t.Fatalf("build report: %v", err)
    }
    if !report.RecoveryReady || report.FailureRatio != 0 || report.LatestSnapshot.State != domain.StateClosed {
        t.Fatalf("healthy closed service changed: ready=%v ratio=%v state=%s",
            report.RecoveryReady, report.FailureRatio, report.LatestSnapshot.State.String())
    }
}
