package insights_test

import (
    "testing"
    "time"

    "hwj-macgo-0020/domain"
    "hwj-macgo-0020/insights"
)

func bug11Snapshot(id string, serviceID domain.ServiceID, ratio float64, at time.Time) domain.HistorySnapshot {
    return domain.HistorySnapshot{
        ID: id, ServiceID: serviceID, Generation: 1, State: domain.StateClosed,
        FailureRatio: ratio, CapturedAt: at, CreatedAt: at, UpdatedAt: at, Version: 1,
    }
}

func TestBug11TriggerCurrentBucketDoesNotRetainEarlierFailureRatio(t *testing.T) {
    now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("reporting-worker")
    analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
    if err != nil { t.Fatal(err) }
    generation, err := domain.NewStateGeneration("generation-reporting-worker", serviceID, 1, now.Add(-4*time.Hour))
    if err != nil { t.Fatal(err) }
    generation.RecordFailure(now.Add(-3*time.Hour))
    generation.RecordSuccess(now.Add(-2*time.Hour))
    if generation.ConsecFailures != 0 {
        t.Fatalf("healthy observation retained consecutive failure state: %d", generation.ConsecFailures)
    }
    snapshots := []domain.HistorySnapshot{
        bug11Snapshot("incident-a", serviceID, 0.9, now.Add(-3*time.Hour+10*time.Minute)),
        bug11Snapshot("incident-b", serviceID, 0.7, now.Add(-3*time.Hour+40*time.Minute)),
        bug11Snapshot("recovery-a", serviceID, 0.1, now.Add(-2*time.Hour+10*time.Minute)),
        bug11Snapshot("recovery-b", serviceID, 0.1, now.Add(-2*time.Hour+40*time.Minute)),
        bug11Snapshot("healthy-a", serviceID, 0, now.Add(-time.Hour+10*time.Minute)),
        bug11Snapshot("healthy-b", serviceID, 0, now.Add(-time.Hour+40*time.Minute)),
    }
    report, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now)
    if err != nil { t.Fatal(err) }
    if len(report.TrendPoints) != 3 { t.Fatalf("trend point count = %d, want 3", len(report.TrendPoints)) }
    latest := report.TrendPoints[len(report.TrendPoints)-1]
    if latest.FailureRatio != 0 {
        t.Fatalf("latest bucket retained prior incident ratio: got %.2f, want 0", latest.FailureRatio)
    }
    if report.FailureRatio != 0 {
        t.Fatalf("current report ratio retained prior incident ratio: got %.2f, want 0", report.FailureRatio)
    }
}

func TestBug11ControlSingleCurrentBucketStillReportsObservedRatio(t *testing.T) {
    now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("billing-worker")
    analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
    if err != nil { t.Fatal(err) }
    report, err := analyzer.BuildServiceReport(serviceID, []domain.HistorySnapshot{
        bug11Snapshot("current", serviceID, 0.25, now.Add(-20*time.Minute)),
    }, nil, nil, nil, now)
    if err != nil { t.Fatal(err) }
    if report.FailureRatio != 0.25 { t.Fatalf("current ratio = %.2f, want 0.25", report.FailureRatio) }
    if len(report.TrendPoints) != 1 || report.TrendPoints[0].FailureRatio != 0.25 {
        t.Fatalf("single current bucket = %#v", report.TrendPoints)
    }
}
