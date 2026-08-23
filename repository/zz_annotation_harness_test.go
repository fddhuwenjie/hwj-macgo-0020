package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/repository"
)

func bug26Sample(t *testing.T, id string, serviceID domain.ServiceID, outcome domain.Outcome, at time.Time) domain.ResultSample {
	t.Helper()
	sample, err := domain.NewResultSample(id, serviceID, 1, outcome, at, at.Truncate(time.Minute))
	if err != nil {
		t.Fatalf("new sample: %v", err)
	}
	return sample
}

func bug26Aggregate(t *testing.T, service string, now time.Time) *domain.CircuitAggregate {
	t.Helper()
	policy, err := domain.NewCircuitPolicy(service, 0.5, 3, 2, time.Minute, 30*time.Second, time.Hour)
	if err != nil {
		t.Fatalf("new policy: %v", err)
	}
	aggregate, err := domain.NewCircuitAggregate(policy, now)
	if err != nil {
		t.Fatalf("new aggregate: %v", err)
	}
	return aggregate
}

func bug26RoundTrip(t *testing.T, aggregate *domain.CircuitAggregate) *domain.CircuitAggregate {
	t.Helper()
	ctx := context.Background()
	options := repository.RepoLocalOptionsDefault()
	options.Root = t.TempDir()
	store, err := repository.NewRepoLocalStore(options)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	if err := store.Create(ctx, "services", "probe-service", aggregate.Version, aggregate); err != nil {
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
	if err := reopened.Read(ctx, "services", "probe-service", &restored); err != nil {
		t.Fatalf("restore aggregate: %v", err)
	}
	return &restored
}

func TestBug26TriggerRejectedMarkIsAtomic(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 0, 0, 0, time.UTC)
	sample := bug26Sample(t, "rejected-mark", domain.MustNewServiceID("probe-service"), domain.OutcomeFailure, now)
	err := sample.MarkAsProbe("")
	if !errors.Is(err, domain.ErrInvalidSample) {
		t.Fatalf("empty permit error = %v, want ErrInvalidSample", err)
	}
	if sample.IsProbe || sample.ProbePermit != "" {
		t.Fatalf("rejected mark mutated sample: is_probe=%v permit=%q", sample.IsProbe, sample.ProbePermit)
	}
}

func TestBug26TriggerProbePermitSurvivesRepositoryRestart(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 10, 0, 0, time.UTC)
	aggregate := bug26Aggregate(t, "probe-service", now)
	sample := bug26Sample(t, "valid-probe", aggregate.ServiceID, domain.OutcomeFailure, now)
	if err := sample.MarkAsProbe("permit-26-valid"); err != nil {
		t.Fatalf("mark valid probe: %v", err)
	}
	aggregate.Samples = append(aggregate.Samples, sample)
	restored := bug26RoundTrip(t, aggregate)
	got := restored.FindSample("valid-probe")
	if got == nil {
		t.Fatal("valid probe sample missing after restart")
	}
	if !got.IsProbe || got.ProbePermit != "permit-26-valid" {
		t.Fatalf("probe link after restart: is_probe=%v permit=%q", got.IsProbe, got.ProbePermit)
	}
}

func TestBug26ControlOrdinarySampleRoundTrip(t *testing.T) {
	now := time.Date(2026, 8, 23, 20, 20, 0, 0, time.UTC)
	aggregate := bug26Aggregate(t, "ordinary-service", now)
	aggregate.Samples = append(aggregate.Samples, bug26Sample(t, "ordinary", aggregate.ServiceID, domain.OutcomeSuccess, now))
	restored := bug26RoundTrip(t, aggregate)
	got := restored.FindSample("ordinary")
	if got == nil {
		t.Fatal("ordinary sample missing after restart")
	}
	if got.IsProbe || got.ProbePermit != "" {
		t.Fatalf("ordinary sample became probe: is_probe=%v permit=%q", got.IsProbe, got.ProbePermit)
	}
}
