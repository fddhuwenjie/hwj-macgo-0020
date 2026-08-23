package repository_test

import (
	"context"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/repository"
)

func bug25Aggregate(t *testing.T, service string, now time.Time) *domain.CircuitAggregate {
	t.Helper()
	policy, err := domain.NewCircuitPolicy(service, 0.5, 3, 1, time.Minute, 30*time.Second, time.Hour)
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	aggregate, err := domain.NewCircuitAggregate(policy, now)
	if err != nil {
		t.Fatalf("new aggregate: %v", err)
	}
	return aggregate
}

func bug25Permit(t *testing.T, aggregate *domain.CircuitAggregate, id string, now time.Time) domain.HalfOpenPermit {
	t.Helper()
	permit, err := domain.NewHalfOpenPermit(id, aggregate.ServiceID, aggregate.Generation.Number, now, now.Add(time.Minute))
	if err != nil {
		t.Fatalf("new permit: %v", err)
	}
	return permit
}

func bug25RoundTrip(t *testing.T, aggregate *domain.CircuitAggregate) *domain.CircuitAggregate {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	options := repository.RepoLocalOptionsDefault()
	options.Root = root
	store, err := repository.NewRepoLocalStore(options)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	if err := store.Create(ctx, "services", "target", aggregate.Version, aggregate); err != nil {
		t.Fatalf("persist aggregate: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	reopened, err := repository.NewRepoLocalStore(options)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()
	var restored domain.CircuitAggregate
	if err := reopened.Read(ctx, "services", "target", &restored); err != nil {
		t.Fatalf("restore aggregate: %v", err)
	}
	return &restored
}

func TestBug25TriggerRevokedPermitSurvivesRepositoryRestart(t *testing.T) {
	now := time.Date(2026, 8, 23, 18, 0, 0, 0, time.UTC)
	aggregate := bug25Aggregate(t, "permit-edge", now)
	permit := bug25Permit(t, aggregate, "permit-revoked", now)
	if err := permit.Acquire(now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	revokedAt := now.Add(2 * time.Second)
	if err := permit.Revoke(revokedAt); err != nil {
		t.Fatal(err)
	}
	if permit.State != domain.PermitRevoked {
		t.Errorf("immediate state = %s, want revoked", permit.State.String())
	}
	if !permit.ResolvedAt.Equal(revokedAt) {
		t.Errorf("immediate resolved_at = %v, want %v", permit.ResolvedAt, revokedAt)
	}
	aggregate.Permits = append(aggregate.Permits, permit)

	restored := bug25RoundTrip(t, aggregate)
	got := restored.FindPermit("permit-revoked")
	if got == nil {
		t.Fatal("revoked permit missing after restart")
	}
	if got.State != domain.PermitRevoked {
		t.Errorf("restored state = %s, want revoked", got.State.String())
	}
	if !got.ResolvedAt.Equal(revokedAt) {
		t.Errorf("restored resolved_at = %v, want %v", got.ResolvedAt, revokedAt)
	}
	if active := restored.ActivePermitCount(); active != 0 {
		t.Errorf("active permit capacity after restart = %d, want 0", active)
	}
}

func TestBug25ControlPendingAndConsumedStatesRoundTrip(t *testing.T) {
	now := time.Date(2026, 8, 23, 19, 0, 0, 0, time.UTC)
	aggregate := bug25Aggregate(t, "control-edge", now)
	pending := bug25Permit(t, aggregate, "permit-pending", now)
	consumed := bug25Permit(t, aggregate, "permit-consumed", now)
	if err := consumed.Acquire(now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := consumed.Consume("result-ok", now.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	aggregate.Permits = append(aggregate.Permits, pending, consumed)

	restored := bug25RoundTrip(t, aggregate)
	gotPending := restored.FindPermit("permit-pending")
	gotConsumed := restored.FindPermit("permit-consumed")
	if gotPending == nil || gotPending.State != domain.PermitPending {
		t.Fatalf("pending permit changed across restart: %#v", gotPending)
	}
	if gotConsumed == nil || gotConsumed.State != domain.PermitConsumed || gotConsumed.ResultID != "result-ok" {
		t.Fatalf("consumed permit changed across restart: %#v", gotConsumed)
	}
	if active := restored.ActivePermitCount(); active != 1 {
		t.Fatalf("control active capacity = %d, want pending-only count 1", active)
	}
}
