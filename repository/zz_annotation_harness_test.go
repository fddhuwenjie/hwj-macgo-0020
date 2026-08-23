package repository

import (
	"context"
	"testing"
	"time"

	"hwj-macgo-0020/audit"
)

type bug09Profile struct {
	Stage string `json:"stage"`
}

func bug09Store(t *testing.T) *RepoLocalStore {
	t.Helper()
	options := RepoLocalOptionsDefault()
	options.Root = t.TempDir()
	store, err := NewRepoLocalStore(options)
	if err != nil {
		t.Fatalf("new local store: %v", err)
	}
	return store
}

func TestBug09TriggerLatestWriteHasMatchingStoredVersion(t *testing.T) {
	ctx := context.Background()
	store := bug09Store(t)
	if err := store.Create(ctx, "snapshots", "rollout", 1, bug09Profile{Stage: "seeded"}); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}
	tx, err := store.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := tx.Write(ctx, "snapshots", "rollout", 1, 2, bug09Profile{Stage: "prepared"}); err != nil {
		t.Fatalf("first transaction write: %v", err)
	}
	if err := tx.Write(ctx, "snapshots", "rollout", 1, 3, bug09Profile{Stage: "committed"}); err != nil {
		t.Fatalf("replacement transaction write: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	results := tx.Results()
	if len(results) != 1 || !results[0].Applied || results[0].Version != 3 {
		t.Fatalf("commit result = %#v, want one applied version-3 result", results)
	}
	version, exists, err := store.ReadVersion(ctx, "snapshots", "rollout")
	if err != nil || !exists {
		t.Fatalf("stored version: version=%d exists=%v err=%v", version, exists, err)
	}
	problems := make([]string, 0, 3)
	if version != 3 {
		problems = append(problems, "stored version did not advance to latest write")
	}
	var profile bug09Profile
	if err := store.Read(ctx, "snapshots", "rollout", &profile); err != nil {
		t.Fatalf("read stored profile: %v", err)
	}
	if profile.Stage != "committed" {
		problems = append(problems, "stored payload did not advance to latest write")
	}
	chain := audit.NewChain()
	first, err := chain.Append(audit.Event{Timestamp: auditTime(), Operation: "snapshot", EntityID: "rollout", Success: true, Details: map[string]string{"version": "1", "stage": "prepared"}})
	if err != nil {
		t.Fatalf("first audit event: %v", err)
	}
	second, err := chain.Append(audit.Event{Timestamp: auditTime(), Operation: "snapshot", EntityID: "rollout", Success: true, Details: map[string]string{"version": "2", "stage": "committed"}})
	if err != nil {
		t.Fatalf("second audit event: %v", err)
	}
	if first.Details["version"] != "1" || second.Details["version"] != "2" || second.Details["stage"] != "committed" {
		problems = append(problems, "new audit event reused an earlier entity projection")
	}
	if len(problems) != 0 {
		t.Fatalf("same-key replacement lost version isolation: %v", problems)
	}
}

func auditTime() time.Time { return time.Unix(1_700_300_000, 0).UTC() }

func TestBug09ControlDistinctKeysRemainIndependent(t *testing.T) {
	ctx := context.Background()
	store := bug09Store(t)
	tx, err := store.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := tx.Write(ctx, "snapshots", "canary", 0, 1, bug09Profile{Stage: "prepared"}); err != nil {
		t.Fatalf("canary write: %v", err)
	}
	if err := tx.Write(ctx, "snapshots", "stable", 0, 1, bug09Profile{Stage: "committed"}); err != nil {
		t.Fatalf("stable write: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	for _, id := range []string{"canary", "stable"} {
		version, exists, err := store.ReadVersion(ctx, "snapshots", id)
		if err != nil || !exists || version != 1 {
			t.Fatalf("%s version: version=%d exists=%v err=%v", id, version, exists, err)
		}
	}
}
