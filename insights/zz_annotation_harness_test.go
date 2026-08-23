package insights_test

import (
    "testing"
    "time"

    "hwj-macgo-0020/domain"
    "hwj-macgo-0020/insights"
)

func bug13Plan(t *testing.T, id string, serviceID domain.ServiceID, now time.Time) domain.RecoveryPlan {
    t.Helper()
    plan, err := domain.NewRecoveryPlan(id, serviceID, []string{"drain", "verify", "restore"}, now)
    if err != nil { t.Fatalf("new recovery plan: %v", err) }
    return plan
}

func TestBug13TriggerRecoverySnapshotDoesNotWriteBackPreviewEdits(t *testing.T) {
    now := time.Date(2026, 8, 23, 15, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("payments-edge")
    collector := insights.NewCollector()
    if err := collector.AddRecoveryPlan(bug13Plan(t, "preview-plan", serviceID, now)); err != nil {
        t.Fatal(err)
    }

    preview := collector.Snapshot(serviceID)
    if len(preview.Plans) != 1 || len(preview.Plans[0].Steps) != 3 { t.Fatalf("preview = %#v", preview.Plans) }
    preview.Plans[0].Steps[0].Done = true
    preview.Plans[0].Steps[0].ExecutedAt = now.Add(time.Minute)

    reread := collector.Snapshot(serviceID)
    if reread.Plans[0].Steps[0].Done || !reread.Plans[0].Steps[0].ExecutedAt.IsZero() {
        t.Fatalf("read-only preview mutated collector plan: %#v", reread.Plans[0].Steps[0])
    }
    if reread.Plans[0].CurrentStep != 0 || reread.Plans[0].State != domain.RecoveryPlanned {
        t.Fatalf("collector plan lifecycle changed: %#v", reread.Plans[0])
    }
}

func TestBug13ControlSnapshotsRemainIndependentAcrossPlans(t *testing.T) {
    now := time.Date(2026, 8, 23, 15, 0, 0, 0, time.UTC)
    serviceID := domain.MustNewServiceID("catalog-edge")
    collector := insights.NewCollector()
    first := bug13Plan(t, "plan-a", serviceID, now)
    second := bug13Plan(t, "plan-b", serviceID, now)
    if err := collector.AddRecoveryPlan(first); err != nil { t.Fatal(err) }
    if err := collector.AddRecoveryPlan(second); err != nil { t.Fatal(err) }
    view := collector.Snapshot(serviceID)
    if len(view.Plans) != 2 { t.Fatalf("plan count = %d, want 2", len(view.Plans)) }
    if view.Plans[0].ID != "plan-a" || view.Plans[1].ID != "plan-b" {
        t.Fatalf("plan ordering changed: %#v", view.Plans)
    }
    if view.Plans[0].Steps[1].Name != "verify" || view.Plans[1].Steps[2].Name != "restore" {
        t.Fatalf("step order changed: %#v %#v", view.Plans[0].Steps, view.Plans[1].Steps)
    }
}
