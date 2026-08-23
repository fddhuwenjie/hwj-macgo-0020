package repository

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
)

// TestRepoLocalStoreRevokedPermitSurvivesRestart reproduces the operational
// bug: a revoked half-open permit must remain revoked with its terminal
// timestamp after the store is restarted from local files.
func TestRepoLocalStoreRevokedPermitSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	expiry := now.Add(time.Minute)
	svcID := domain.MustNewServiceID("payments-api")

	dir := t.TempDir()
	store, err := NewRepoLocalStore(RepoLocalOptions{Root: filepath.Join(dir, ".repo")})
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	defer store.Close()

	agg := &domain.CircuitAggregate{
		ServiceID:  svcID,
		Generation: domain.StateGeneration{Number: 1, State: domain.StateHalfOpen},
		Permits: []domain.HalfOpenPermit{
			func() domain.HalfOpenPermit {
				p, err := domain.NewHalfOpenPermit("pmt-revoked", svcID, 1, now, expiry)
				if err != nil {
					t.Fatalf("new permit: %v", err)
				}
				if err := p.Acquire(now); err != nil {
					t.Fatalf("acquire: %v", err)
				}
				if err := p.Revoke(now); err != nil {
					t.Fatalf("revoke: %v", err)
				}
				return p
			}(),
		},
		Version:   2,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := store.Write(ctx, "services", svcID.String(), agg.Version, agg); err != nil {
		t.Fatalf("write: %v", err)
	}

	reopened, err := NewRepoLocalStore(RepoLocalOptions{Root: filepath.Join(dir, ".repo")})
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer reopened.Close()

	var loaded domain.CircuitAggregate
	if err := reopened.Read(ctx, "services", svcID.String(), &loaded); err != nil {
		t.Fatalf("read after restart: %v", err)
	}
	if len(loaded.Permits) != 1 {
		t.Fatalf("permit count: got %d want 1", len(loaded.Permits))
	}
	if loaded.Permits[0].State != domain.PermitRevoked {
		t.Fatalf("revoked permit resurrected as %s after restart", loaded.Permits[0].State)
	}
	if loaded.Permits[0].ResolvedAt.IsZero() {
		t.Fatal("terminal timestamp lost after restart")
	}
	if active := loaded.ActivePermitCount(); active != 0 {
		t.Fatalf("revoked permit counted as active after restart: %d", active)
	}
}
