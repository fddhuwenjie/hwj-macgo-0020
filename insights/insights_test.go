package insights

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
)

func TestAnalyzerBuildsServiceReportWithoutMutatingInputs(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("payments-api")
	snapshots := []domain.HistorySnapshot{
		makeSnapshot("s1", serviceID, domain.StateClosed, 0.10, now.Add(-3*time.Hour)),
		makeSnapshot("s2", serviceID, domain.StateOpen, 0.80, now.Add(-2*time.Hour)),
		makeSnapshot("s3", serviceID, domain.StateRecovering, 0.30, now.Add(-time.Hour)),
	}
	transitions := []domain.TransitionDecision{
		makeTransition("t1", serviceID, domain.StateClosed, domain.StateOpen, now.Add(-2*time.Hour)),
		makeTransition("t2", serviceID, domain.StateOpen, domain.StateRecovering, now.Add(-time.Hour)),
	}
	analyzer, err := NewAnalyzer(DefaultAnalyzerOptions())
	if err != nil {
		t.Fatal(err)
	}
	report, err := analyzer.BuildServiceReport(serviceID, snapshots, transitions, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.ServiceID != serviceID.String() || report.SnapshotCount != 3 || report.TransitionCount != 2 {
		t.Fatalf("unexpected report identity/counts: %+v", report)
	}
	if report.LatestSnapshot == nil || report.LatestSnapshot.ID != "s3" {
		t.Fatalf("latest snapshot not selected: %+v", report.LatestSnapshot)
	}
	if report.PeakRisk <= report.RiskScore {
		t.Fatalf("expected historical peak above current risk: peak=%d current=%d", report.PeakRisk, report.RiskScore)
	}
	if len(report.TrendPoints) != 3 {
		t.Fatalf("expected three populated trend points, got %d", len(report.TrendPoints))
	}
	report.LatestSnapshot.ID = "changed"
	if snapshots[2].ID != "s3" {
		t.Fatal("report aliases the caller-owned snapshot")
	}
}

func TestAnalyzerFiltersOtherServicesAndRejectsFutureRecords(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("orders-api")
	otherID := domain.MustNewServiceID("search-api")
	analyzer, err := NewAnalyzer(DefaultAnalyzerOptions())
	if err != nil {
		t.Fatal(err)
	}
	snapshots := []domain.HistorySnapshot{
		makeSnapshot("mine", serviceID, domain.StateClosed, 0.05, now.Add(-time.Hour)),
		makeSnapshot("other", otherID, domain.StateOpen, 0.90, now.Add(-time.Hour)),
	}
	report, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.SnapshotCount != 1 || report.LatestSnapshot.ID != "mine" {
		t.Fatalf("other service leaked into report: %+v", report)
	}
	snapshots = append(snapshots, makeSnapshot("future", serviceID, domain.StateClosed, 0, now.Add(time.Minute)))
	if _, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now); err == nil {
		t.Fatal("expected future snapshot to be rejected")
	}
}

func TestAlertPolicyDetectsCriticalAndPersistentRisk(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	report := ServiceReport{
		ServiceID:      "checkout-api",
		GeneratedAt:    now,
		RiskScore:      90,
		RiskBand:       RiskCritical,
		FailureRatio:   0.90,
		Trend:          TrendWorsening,
		TrendSlope:     8,
		RiskVolatility: 25,
		TrendPoints: []TrendPoint{
			{AverageRisk: 70},
			{AverageRisk: 80},
			{AverageRisk: 90},
		},
		StateDurations: []StateDuration{{State: domain.StateOpen, Duration: time.Hour}},
	}
	alerts := EvaluateAlerts(report, DefaultAlertPolicy(DefaultAnalyzerOptions()))
	if len(alerts) < 5 {
		t.Fatalf("expected several independent findings, got %d: %+v", len(alerts), alerts)
	}
	if alerts[0].Severity != SeverityCritical {
		t.Fatalf("alerts are not ordered by severity: %+v", alerts)
	}
	codes := make(map[string]bool)
	for _, alert := range alerts {
		codes[alert.Code] = true
	}
	for _, code := range []string{"critical_risk", "high_failure_ratio", "persistent_high_risk", "open_too_long"} {
		if !codes[code] {
			t.Fatalf("missing alert code %q: %+v", code, alerts)
		}
	}
}

func TestCollectorConcurrentWritesCopiesAndPrunes(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("profile-api")
	collector := NewCollector()
	var workers sync.WaitGroup
	for index := 0; index < 32; index++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			snapshot := makeSnapshot(
				"snapshot-"+time.Duration(index).String(),
				serviceID,
				domain.StateClosed,
				float64(index)/100,
				now.Add(time.Duration(index-32)*time.Minute),
			)
			if err := collector.AddSnapshot(snapshot); err != nil {
				t.Errorf("add snapshot: %v", err)
			}
		}(index)
	}
	workers.Wait()
	view := collector.Snapshot(serviceID)
	if len(view.Snapshots) != 32 {
		t.Fatalf("lost concurrent writes: %d", len(view.Snapshots))
	}
	view.Snapshots[0].ID = "changed"
	if collector.Snapshot(serviceID).Snapshots[0].ID == "changed" {
		t.Fatal("collector snapshot aliases internal storage")
	}
	removed := collector.PruneBefore(now.Add(-16 * time.Minute))
	if removed != 16 {
		t.Fatalf("unexpected prune count: got %d want 16", removed)
	}
	collector.Reset()
	if len(collector.ServiceIDs()) != 0 {
		t.Fatal("reset did not clear collector")
	}
}

func TestFleetReportOrderingComparisonAndFiltering(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	analyzer, err := NewAnalyzer(DefaultAnalyzerOptions())
	if err != nil {
		t.Fatal(err)
	}
	reports := []ServiceReport{
		{ServiceID: "healthy", GeneratedAt: now, RiskScore: 10, RiskBand: RiskHealthy},
		{ServiceID: "critical-b", GeneratedAt: now, RiskScore: 90, RiskBand: RiskCritical},
		{ServiceID: "critical-a", GeneratedAt: now, RiskScore: 90, RiskBand: RiskCritical},
	}
	fleet, err := analyzer.BuildFleetReport(reports, now)
	if err != nil {
		t.Fatal(err)
	}
	if fleet.ServiceCount != 3 || fleet.TopServices[0].ServiceID != "critical-a" {
		t.Fatalf("fleet ordering is not deterministic: %+v", fleet.TopServices)
	}
	critical := ServicesByBand(reports, RiskCritical)
	if len(critical) != 2 || critical[0].ServiceID != "critical-a" {
		t.Fatalf("band filter is not stable: %+v", critical)
	}
	previous := fleet.Copy()
	previous.GeneratedAt = now.Add(-time.Hour)
	previous.AverageRisk -= 10
	delta, err := CompareFleetReports(previous, fleet)
	if err != nil || delta.AverageRiskChange != 10 {
		t.Fatalf("unexpected fleet delta: %+v err=%v", delta, err)
	}
}

func TestJSONAndCSVExports(t *testing.T) {
	now := time.Date(2026, 8, 21, 12, 0, 0, 0, time.UTC)
	report := ServiceReport{
		ServiceID:   "billing-api",
		GeneratedAt: now,
		RiskScore:   80,
		RiskBand:    RiskCritical,
		Alerts: []Alert{{
			Code:       "critical_risk",
			ServiceID:  "billing-api",
			Severity:   SeverityCritical,
			Summary:    "risk high",
			ObservedAt: now,
			Value:      80,
			Threshold:  75,
		}},
	}
	var jsonBuffer bytes.Buffer
	if err := WriteServiceJSON(&jsonBuffer, report, true); err != nil {
		t.Fatal(err)
	}
	var decoded ServiceReport
	if err := json.Unmarshal(jsonBuffer.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ServiceID != report.ServiceID {
		t.Fatalf("json round-trip mismatch: %+v", decoded)
	}
	fleet := FleetReport{GeneratedAt: now, TopServices: []ServiceReport{report}, Alerts: report.Alerts}
	var csvBuffer bytes.Buffer
	if err := WriteFleetCSV(&csvBuffer, fleet); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(csvBuffer.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[1][0] != report.ServiceID {
		t.Fatalf("unexpected fleet csv: %#v", rows)
	}
	var alertsBuffer bytes.Buffer
	if err := WriteAlertsCSV(&alertsBuffer, fleet); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(alertsBuffer.String(), "critical_risk") {
		t.Fatalf("alert export omitted code: %s", alertsBuffer.String())
	}
}

func TestTrendHelpers(t *testing.T) {
	points := []TrendPoint{
		{AverageRisk: 10, FailureRatio: 0.1},
		{AverageRisk: 20, FailureRatio: 0.2},
		{AverageRisk: 30, FailureRatio: 0.3},
		{AverageRisk: 40, FailureRatio: 0.4},
	}
	smoothed := MovingAverage(points, 2)
	if len(smoothed) != len(points) || smoothed[3].AverageRisk != 35 {
		t.Fatalf("unexpected moving average: %+v", smoothed)
	}
	if got := ExponentialMovingAverage(points, 0.5); got != 31.25 {
		t.Fatalf("unexpected exponential moving average: %v", got)
	}
	if got := RiskPercentile(points, 0.75); got != 30 {
		t.Fatalf("unexpected percentile: %v", got)
	}
	if got := ConsecutiveRiskWindows(points, 25); got != 2 {
		t.Fatalf("unexpected consecutive count: %d", got)
	}
}

func TestInvalidOptionsAndDuplicateFleetServices(t *testing.T) {
	options := DefaultAnalyzerOptions()
	options.ElevatedRisk = 80
	options.HighRisk = 50
	if _, err := NewAnalyzer(options); err == nil {
		t.Fatal("expected unordered thresholds to be rejected")
	}
	analyzer, err := NewAnalyzer(DefaultAnalyzerOptions())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	reports := []ServiceReport{
		{ServiceID: "duplicate", GeneratedAt: now},
		{ServiceID: "duplicate", GeneratedAt: now},
	}
	if _, err := analyzer.BuildFleetReport(reports, now); err == nil {
		t.Fatal("expected duplicate fleet services to be rejected")
	}
}

func TestRecoveryAfterFailureResetsConsecutiveCount(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	svc := domain.MustNewServiceID("payments-api")
	gen, err := domain.NewStateGeneration("gen-payments-api-1", svc, 1, now.Add(-2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	gen.RecordFailure(now.Add(-90 * time.Minute))
	gen.RecordFailure(now.Add(-80 * time.Minute))
	gen.RecordFailure(now.Add(-70 * time.Minute))
	gen.RecordSuccess(now.Add(-30 * time.Minute))
	gen.RecordSuccess(now.Add(-20 * time.Minute))
	if gen.ConsecFailures != 0 {
		t.Fatalf("consecutive failures must reset after success observations: got %d", gen.ConsecFailures)
	}
}

func TestTrendBucketsUseOnlyOwnSamples(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("orders-api")
	options := DefaultAnalyzerOptions()
	options.Lookback = 4 * time.Hour
	options.BucketWidth = time.Hour
	analyzer, err := NewAnalyzer(options)
	if err != nil {
		t.Fatal(err)
	}
	snapshots := []domain.HistorySnapshot{
		makeSnapshot("s1", serviceID, domain.StateOpen, 0.90, now.Add(-3*time.Hour-30*time.Minute)),
		makeSnapshot("s2", serviceID, domain.StateOpen, 0.95, now.Add(-3*time.Hour+15*time.Minute)),
		makeSnapshot("s3", serviceID, domain.StateClosed, 0.02, now.Add(-30*time.Minute)),
		makeSnapshot("s4", serviceID, domain.StateClosed, 0.00, now.Add(-15*time.Minute)),
	}
	report, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.TrendPoints) == 0 {
		t.Fatalf("expected populated trend buckets, got none")
	}
	failureBucket := report.TrendPoints[0]
	if failureBucket.FailureRatio < 0.5 {
		t.Fatalf("first bucket must reflect its own failed samples: got %f", failureBucket.FailureRatio)
	}
	current := report.TrendPoints[len(report.TrendPoints)-1]
	if current.FailureRatio >= 0.1 {
		t.Fatalf("current bucket must only use its own samples: got %f", current.FailureRatio)
	}
}

func TestReportFailureRatioReflectsCurrentBucket(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("billing-api")
	options := DefaultAnalyzerOptions()
	options.Lookback = 4 * time.Hour
	options.BucketWidth = time.Hour
	analyzer, err := NewAnalyzer(options)
	if err != nil {
		t.Fatal(err)
	}
	snapshots := []domain.HistorySnapshot{
		makeSnapshot("s1", serviceID, domain.StateOpen, 0.90, now.Add(-3*time.Hour-time.Minute)),
		makeSnapshot("s2", serviceID, domain.StateClosed, 0.00, now.Add(-time.Hour+time.Minute)),
	}
	report, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.FailureRatio >= 0.1 {
		t.Fatalf("report failure ratio must reflect current bucket, not stale failures: got %f", report.FailureRatio)
	}
	for _, alert := range report.Alerts {
		if alert.Code == "high_failure_ratio" {
			t.Fatalf("stale failure ratio must not trigger high_failure_ratio alert: %+v", alert)
		}
	}
}

func TestCurrentBucketStillWithFailuresIsPreserved(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	serviceID := domain.MustNewServiceID("shipping-api")
	options := DefaultAnalyzerOptions()
	options.Lookback = 4 * time.Hour
	options.BucketWidth = time.Hour
	analyzer, err := NewAnalyzer(options)
	if err != nil {
		t.Fatal(err)
	}
	snapshots := []domain.HistorySnapshot{
		makeSnapshot("s1", serviceID, domain.StateOpen, 0.90, now.Add(-3*time.Hour-time.Minute)),
		makeSnapshot("s2", serviceID, domain.StateOpen, 0.80, now.Add(-time.Hour+time.Minute)),
	}
	report, err := analyzer.BuildServiceReport(serviceID, snapshots, nil, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	current := report.TrendPoints[len(report.TrendPoints)-1]
	if current.FailureRatio < 0.5 {
		t.Fatalf("current bucket with ongoing failures must be preserved: got %f", current.FailureRatio)
	}
	if report.FailureRatio < 0.5 {
		t.Fatalf("report failure ratio must reflect current bucket with failures: got %f", report.FailureRatio)
	}
	found := false
	for _, alert := range report.Alerts {
		if alert.Code == "high_failure_ratio" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected high_failure_ratio alert for ongoing failures: %+v", report.Alerts)
	}
}

func makeSnapshot(id string, serviceID domain.ServiceID, state domain.State, failureRatio float64, at time.Time) domain.HistorySnapshot {
	return domain.HistorySnapshot{
		ID:           id,
		ServiceID:    serviceID,
		Generation:   1,
		State:        state,
		TotalSamples: 100,
		FailureCount: int(failureRatio * 100),
		FailureRatio: failureRatio,
		CapturedAt:   at,
		CreatedAt:    at,
		UpdatedAt:    at,
	}
}

func makeTransition(id string, serviceID domain.ServiceID, from, to domain.State, at time.Time) domain.TransitionDecision {
	return domain.TransitionDecision{
		ID:          id,
		ServiceID:   serviceID,
		FromState:   from,
		ToState:     to,
		Generation:  1,
		DecidedAt:   at,
		EffectiveAt: at,
		CreatedAt:   at,
		UpdatedAt:   at,
	}
}
