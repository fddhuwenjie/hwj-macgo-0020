package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/repository"
)

func TestBug01LateProbeCannotCloseNewGeneration(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 21, 9, 0, 0, 0, time.UTC)
	options := repository.RepoLocalOptionsDefault()
	options.Root = t.TempDir()

	store, err := repository.NewRepoLocalStore(options)
	if err != nil {
		t.Fatalf("open repository: %v", err)
	}

	policy, err := domain.NewCircuitPolicy("transcoder-a", 0.8, 3, 1, time.Minute, 10*time.Second, time.Minute)
	if err != nil {
		t.Fatalf("create policy: %v", err)
	}
	base, err := domain.NewCircuitAggregate(policy, now)
	if err != nil {
		t.Fatalf("create aggregate: %v", err)
	}
	base.Generation.State = domain.StateHalfOpen
	base.Generation.UpdatedAt = now
	if err := store.Create(ctx, "services", "transcoder-a", 1, base); err != nil {
		t.Fatalf("persist first generation: %v", err)
	}

	// The old probe prepares its result while generation 1 is still current,
	// but deliberately delays the transaction commit.
	late := base.Copy()
	late.Generation.RecordProbeResult(domain.OutcomeSuccess, now.Add(time.Second))
	lateDecision, err := domain.NewTransitionDecision(
		"late-probe", late.ServiceID, domain.StateHalfOpen, domain.StateClosed,
		domain.ReasonProbeSuccess, 1, "late generation-1 callback", now.Add(time.Second),
	)
	if err != nil {
		t.Fatalf("create late transition: %v", err)
	}
	late.Transitions = append(late.Transitions, lateDecision)
	late.BumpVersion(now.Add(time.Second))
	lateTx, err := store.Begin(ctx)
	if err != nil {
		t.Fatalf("begin late transaction: %v", err)
	}
	if err := lateTx.Write(ctx, "services", "transcoder-a", 1, 2, late); err != nil {
		t.Fatalf("stage late transaction: %v", err)
	}

	// A newer failed probe reopens the breaker and atomically publishes generation 2.
	current := base.Copy()
	current.Generation.Number = 2
	current.Generation.ID = "gen-transcoder-a-2"
	current.Generation.State = domain.StateOpen
	current.Generation.StartedAt = now.Add(2 * time.Second)
	current.Generation.UpdatedAt = now.Add(2 * time.Second)
	current.Generation.Version++
	currentDecision, err := domain.NewTransitionDecision(
		"current-probe", current.ServiceID, domain.StateHalfOpen, domain.StateOpen,
		domain.ReasonProbeFailure, 2, "generation-2 probe reopened circuit", now.Add(2*time.Second),
	)
	if err != nil {
		t.Fatalf("create current transition: %v", err)
	}
	current.Transitions = append(current.Transitions, currentDecision)
	current.BumpVersion(now.Add(2 * time.Second))
	currentTx, err := store.Begin(ctx)
	if err != nil {
		t.Fatalf("begin current transaction: %v", err)
	}
	if err := currentTx.Write(ctx, "services", "transcoder-a", 1, 2, current); err != nil {
		t.Fatalf("stage current transaction: %v", err)
	}
	if err := currentTx.Commit(ctx); err != nil {
		t.Fatalf("commit generation 2: %v", err)
	}

	// The delayed generation-1 commit must be rejected and must not alter the
	// current generation, its state, or the transition history.
	lateErr := lateTx.Commit(ctx)
	if !errors.Is(lateErr, repository.RepoErrVersionConflict) {
		t.Errorf("late generation commit error = %v, want version conflict", lateErr)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close repository after late callback: %v", err)
	}
	store, err = repository.NewRepoLocalStore(options)
	if err != nil {
		t.Fatalf("reopen repository: %v", err)
	}
	var reopened domain.CircuitAggregate
	if err := store.Read(ctx, "services", "transcoder-a", &reopened); err != nil {
		t.Fatalf("read after reopen: %v", err)
	}
	if reopened.Generation.Number != 2 || reopened.Generation.State != domain.StateOpen {
		t.Errorf("state after late callback = generation %d/%s, want 2/open", reopened.Generation.Number, reopened.Generation.State)
	}
	latest := reopened.LatestTransition()
	if latest == nil || latest.Generation != 2 || latest.Reason != domain.ReasonProbeFailure {
		t.Errorf("latest transition after late callback = %#v, want generation-2 probe failure", latest)
	}

	// A failure must not poison the optimistic version. A later valid CAS can
	// still publish generation 3, and that state must survive another reopen.
	next := current.Copy()
	next.Generation.Number = 3
	next.Generation.ID = "gen-transcoder-a-3"
	next.Generation.StartedAt = now.Add(3 * time.Second)
	next.Generation.UpdatedAt = now.Add(3 * time.Second)
	next.Generation.Version++
	next.BumpVersion(now.Add(3 * time.Second))
	nextTx, err := store.Begin(ctx)
	if err != nil {
		t.Fatalf("begin generation-3 transaction: %v", err)
	}
	if err := nextTx.Write(ctx, "services", "transcoder-a", 2, 3, next); err != nil {
		t.Fatalf("stage generation 3: %v", err)
	}
	if err := nextTx.Commit(ctx); err != nil {
		t.Errorf("valid generation-3 commit after rejected callback: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close repository after generation 3: %v", err)
	}
	store, err = repository.NewRepoLocalStore(options)
	if err != nil {
		t.Fatalf("second reopen repository: %v", err)
	}
	defer store.Close()
	var final domain.CircuitAggregate
	if err := store.Read(ctx, "services", "transcoder-a", &final); err != nil {
		t.Fatalf("read generation 3: %v", err)
	}
	if final.Generation.Number != 3 || final.Generation.State != domain.StateOpen || final.Version != 3 {
		t.Errorf("final state = generation %d/%s version %d, want 3/open version 3", final.Generation.Number, final.Generation.State, final.Version)
	}
}
