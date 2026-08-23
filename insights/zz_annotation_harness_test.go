package insights_test

import (
    "testing"
    "time"

    "hwj-macgo-0020/domain"
    "hwj-macgo-0020/insights"
)

func bug17Snapshot(id string, serviceID domain.ServiceID, ratio float64, at time.Time) domain.HistorySnapshot {
    return domain.HistorySnapshot{ID: id, ServiceID: serviceID, Generation: 1, State: domain.StateClosed,
        FailureRatio: ratio, CapturedAt: at, CreatedAt: at, UpdatedAt: at, Version: 1}
}

func bug17HasPersistentAlert(alerts []insights.Alert) bool {
    for _, alert := range alerts {
        if alert.Code == "persistent_high_risk" { return true }
    }
    return false
}

func TestBug17TriggerRecoveredWindowDoesNotRetainHistoricalPersistentAlert(t *testing.T) {
    now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("gateway-edge")
    options := insights.DefaultAnalyzerOptions()
    analyzer, err := insights.NewAnalyzer(options)
    if err != nil { t.Fatal(err) }
    snapshots := []domain.HistorySnapshot{
        bug17Snapshot("old-1", serviceID, 1, now.Add(-4*time.Hour+10*time.Minute)),
        bug17Snapshot("old-2", serviceID, 1, now.Add(-3*time.Hour+10*time.Minute)),
        bug17Snapshot("old-3", serviceID, 1, now.Add(-2*time.Hour+10*time.Minute)),
        bug17Snapshot("recovered", serviceID, 0, now.Add(-time.Hour+10*time.Minute)),
    }
    report, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now)
    if err != nil { t.Fatal(err) }
    if report.LatestSnapshot == nil || report.LatestSnapshot.State != domain.StateClosed || report.LatestSnapshot.FailureRatio != 0 {
        t.Fatalf("latest snapshot no longer represents recovered health: %#v", report.LatestSnapshot)
    }
    if report.RiskScore >= options.HighRisk {
        t.Errorf("healthy tail window projected high risk: score=%d threshold=%d", report.RiskScore, options.HighRisk)
    }
    if bug17HasPersistentAlert(report.Alerts) {
        t.Fatalf("recovered latest window retained persistent alert: %#v", report.Alerts)
    }
}

func TestBug17ControlCurrentConsecutiveHighRiskStillAlerts(t *testing.T) {
    now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("checkout-edge")
    analyzer, err := insights.NewAnalyzer(insights.DefaultAnalyzerOptions())
    if err != nil { t.Fatal(err) }
    snapshots := []domain.HistorySnapshot{
        bug17Snapshot("high-1", serviceID, 1, now.Add(-3*time.Hour+10*time.Minute)),
        bug17Snapshot("high-2", serviceID, 1, now.Add(-2*time.Hour+10*time.Minute)),
        bug17Snapshot("high-3", serviceID, 1, now.Add(-time.Hour+10*time.Minute)),
    }
    report, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now)
    if err != nil { t.Fatal(err) }
    if !bug17HasPersistentAlert(report.Alerts) {
        t.Fatalf("current consecutive high risk missed alert: %#v", report.Alerts)
    }
}
