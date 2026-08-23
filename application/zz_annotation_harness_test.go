package application

import (
    "testing"
    "time"

    "hwj-macgo-0020/domain"
)

func bug08Quarantine(t *testing.T, now time.Time) domain.ForcedQuarantine {
    t.Helper()
    quarantine, err := domain.NewForcedQuarantine(
        "q-bug08", "payments", "operator isolation", "on-call", 3, now, now.Add(time.Hour),
    )
    if err != nil {
        t.Fatal(err)
    }
    return quarantine
}

func TestBug08TriggerActiveIsolationRejectsHalfOpen(t *testing.T) {
    now := time.Unix(1_700_002_400, 0).UTC()
    policy, err := domain.NewCircuitPolicy("payments", 0.5, 2, 2, time.Minute, time.Minute, time.Hour)
    if err != nil {
        t.Fatal(err)
    }
    aggregate, err := domain.NewCircuitAggregate(policy, now)
    if err != nil {
        t.Fatal(err)
    }
    quarantine := bug08Quarantine(t, now)
    aggregate.Quarantine = &quarantine
    aggregate.Generation.State = domain.StateHalfOpen
    if err := aggregate.ValidateInvariants(now); err == nil {
        t.Fatal("active isolation allowed a half-open generation to issue probes")
    }
}

func TestBug08TriggerSingleSlotRecoveryRemainsValid(t *testing.T) {
    command := RecoverCommand{
        ServiceID: "payments",
        Plan: RecoveryPlan{Reason: "isolation revoked", HalfOpenCapacity: 1, MinSamples: 1},
    }
    if err := command.Validate(); err != nil {
        t.Fatalf("one-slot recovery plan was rejected: %v", err)
    }
}

func TestBug08ControlLegalIsolationAndRecoveryPaths(t *testing.T) {
    now := time.Unix(1_700_002_400, 0).UTC()
    policy, err := domain.NewCircuitPolicy("payments", 0.5, 2, 2, time.Minute, time.Minute, time.Hour)
    if err != nil {
        t.Fatal(err)
    }
    aggregate, err := domain.NewCircuitAggregate(policy, now)
    if err != nil {
        t.Fatal(err)
    }
    quarantine := bug08Quarantine(t, now)
    aggregate.Quarantine = &quarantine
    aggregate.Generation.State = domain.StateQuarantined
    if err := aggregate.ValidateInvariants(now); err != nil {
        t.Fatalf("quarantined generation was rejected: %v", err)
    }
    command := RecoverCommand{
        ServiceID: "payments",
        Plan: RecoveryPlan{Reason: "controlled restart", HalfOpenCapacity: 2, MinSamples: 1},
    }
    if err := command.Validate(); err != nil {
        t.Fatalf("ordinary recovery plan was rejected: %v", err)
    }
}
