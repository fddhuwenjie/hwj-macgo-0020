package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"hwj-macgo-0020/domain"
)

// loadVersion reads the durable envelope version for kind/id, failing the
// test if the object is missing or corrupt.
func loadVersion(t *testing.T, store *RepoLocalStore, kind, id string) int64 {
	t.Helper()
	path, err := store.paths.ObjectPath(kind, id)
	if err != nil {
		t.Fatalf("ObjectPath: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s/%s: %v", kind, id, err)
	}
	var env repoEnvelope
	if err := store.codec.Unmarshal(data, &env); err != nil {
		t.Fatalf("unmarshal %s/%s: %v", kind, id, err)
	}
	return env.Version
}

// loadPayload reads and decodes the durable payload for kind/id, failing the
// test if the object is missing or corrupt.
func loadPayload(t *testing.T, store *RepoLocalStore, kind, id string) payloadValue {
	t.Helper()
	path, err := store.paths.ObjectPath(kind, id)
	if err != nil {
		t.Fatalf("ObjectPath: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s/%s: %v", kind, id, err)
	}
	var env repoEnvelope
	if err := store.codec.Unmarshal(data, &env); err != nil {
		t.Fatalf("unmarshal %s/%s: %v", kind, id, err)
	}
	var out payloadValue
	if err := store.codec.Unmarshal(env.Data, &out); err != nil {
		t.Fatalf("decode payload %s/%s: %v", kind, id, err)
	}
	return out
}

func newTestLocalStore(t *testing.T) *RepoLocalStore {
	t.Helper()
	dir := t.TempDir()
	store, err := NewRepoLocalStore(RepoLocalOptions{
		Root:           dir,
		FileMode:       0o644,
		DirMode:        0o755,
		SyncAfterWrite: false,
	})
	if err != nil {
		t.Fatalf("NewRepoLocalStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

type payloadValue struct {
	Label string `json:"label"`
}

// TestCompareAndWriteRejectsStaleSnapshot reproduces the lost-update bug: a
// writer holding an old base version must fail with a version conflict once a
// fresher commit has landed, rather than silently overwriting it.
func TestCompareAndWriteRejectsStaleSnapshot(t *testing.T) {
	store := newTestLocalStore(t)
	ctx := context.Background()

	// Seed the object at version 1.
	if err := store.CompareAndWrite(ctx, "services", "svc-a", 0, 1, payloadValue{Label: "v1"}); err != nil {
		t.Fatalf("seed write: %v", err)
	}

	// Simulate two readers loading the same base version.
	base := loadVersion(t, store, "services", "svc-a")

	// The first writer commits version 2 from the current base.
	if err := store.CompareAndWrite(ctx, "services", "svc-a", base, base+1, payloadValue{Label: "v2"}); err != nil {
		t.Fatalf("first write should succeed on current base: %v", err)
	}

	// A second writer still using the same stale base must NOT overwrite v2.
	err := store.CompareAndWrite(ctx, "services", "svc-a", base, base+1, payloadValue{Label: "stale"})
	if !errors.Is(err, RepoErrVersionConflict) {
		t.Fatalf("stale write should return version conflict, got %v", err)
	}

	// The durable copy must remain v2 in both version and payload — the
	// stale "stale" payload must not have overwritten the winner.
	if got := loadVersion(t, store, "services", "svc-a"); got != base+1 {
		t.Fatalf("durable version overwritten by stale write: got %d, want %d", got, base+1)
	}
	if p := loadPayload(t, store, "services", "svc-a"); p.Label != "v2" {
		t.Fatalf("durable payload overwritten by stale write: got %q, want %q", p.Label, "v2")
	}
}

// TestCompareAndWriteLatestVersionSucceeds confirms that an update built on
// the latest durable version still succeeds after a stale write was rejected.
func TestCompareAndWriteLatestVersionSucceeds(t *testing.T) {
	store := newTestLocalStore(t)
	ctx := context.Background()

	if err := store.CompareAndWrite(ctx, "services", "svc-a", 0, 1, payloadValue{Label: "v1"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// Advance the durable version so the original base becomes stale.
	if err := store.CompareAndWrite(ctx, "services", "svc-a", 1, 2, payloadValue{Label: "v2"}); err != nil {
		t.Fatalf("advance: %v", err)
	}
	latest := loadVersion(t, store, "services", "svc-a")

	// A stale attempt still using the old base (1) must be rejected.
	if err := store.CompareAndWrite(ctx, "services", "svc-a", 1, 2, payloadValue{Label: "stale"}); err == nil {
		t.Fatalf("stale write should fail; durable moved on to version %d", latest)
	} else if !errors.Is(err, RepoErrVersionConflict) {
		t.Fatalf("stale write should return version conflict, got %v", err)
	}

	// An update against the *latest* version succeeds.
	if err := store.CompareAndWrite(ctx, "services", "svc-a", latest, latest+1, payloadValue{Label: "fresh"}); err != nil {
		t.Fatalf("fresh write should succeed: %v", err)
	}
}

// TestCompareAndWriteCreateGuardsExisting makes Create (expectedVersion 0)
// fail when the object already exists.
func TestCompareAndWriteCreateGuardsExisting(t *testing.T) {
	store := newTestLocalStore(t)
	ctx := context.Background()

	if err := store.Create(ctx, "services", "svc-a", 1, payloadValue{Label: "first"}); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := store.Create(ctx, "services", "svc-a", 1, payloadValue{Label: "second"}); err == nil {
		t.Fatalf("duplicate create should conflict")
	} else if !errors.Is(err, RepoErrVersionConflict) {
		t.Fatalf("duplicate create should return version conflict, got %v", err)
	}
}

// TestCompareAndWriteUnconditionalPreserved ensures the -1 sentinel (used by
// Write) still overwrites unconditionally, preserving legacy behaviour for
// callers that opt out of optimistic concurrency.
func TestCompareAndWriteUnconditionalPreserved(t *testing.T) {
	store := newTestLocalStore(t)
	ctx := context.Background()

	if err := store.CompareAndWrite(ctx, "services", "svc-a", 0, 1, payloadValue{Label: "v1"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// Unconditional overwrite ignores the version precondition entirely.
	if err := store.Write(ctx, "services", "svc-a", 5, payloadValue{Label: "forced"}); err != nil {
		t.Fatalf("unconditional write: %v", err)
	}
	if got := loadVersion(t, store, "services", "svc-a"); got != 5 {
		t.Fatalf("unconditional write should set version 5, got %d", got)
	}
}

// TestTransactionRejectsStaleSnapshot reproduces the batch/transaction variant
// of the lost update: a queued write carrying an old expectedVersion must be
// rejected at commit time once the durable object advanced.
func TestTransactionRejectsStaleSnapshot(t *testing.T) {
	store := newTestLocalStore(t)
	ctx := context.Background()

	if err := store.CompareAndWrite(ctx, "services", "svc-a", 0, 1, payloadValue{Label: "v1"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	base := loadVersion(t, store, "services", "svc-a")

	// A competing single write lands version 2 before the transaction commits.
	if err := store.CompareAndWrite(ctx, "services", "svc-a", base, base+1, payloadValue{Label: "v2"}); err != nil {
		t.Fatalf("competing write: %v", err)
	}

	tx, err := store.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	// Queue a write built on the stale base version.
	if err := tx.Write(ctx, "services", "svc-a", base, base+1, payloadValue{Label: "stale-tx"}); err != nil {
		t.Fatalf("queue write: %v", err)
	}
	if err := tx.Commit(ctx); err == nil {
		t.Fatalf("stale transaction commit should fail")
	} else if !errors.Is(err, RepoErrVersionConflict) {
		t.Fatalf("stale transaction commit should return version conflict, got %v", err)
	}

	// The durable object must still be v2, untouched by the stale transaction.
	if got := loadVersion(t, store, "services", "svc-a"); got != base+1 {
		t.Fatalf("stale transaction overwrote durable copy: got %d, want %d", got, base+1)
	}
	if p := loadPayload(t, store, "services", "svc-a"); p.Label != "v2" {
		t.Fatalf("stale transaction overwrote durable payload: got %q, want %q", p.Label, "v2")
	}

	// A transaction built on the latest version commits successfully.
	tx2, err := store.Begin(ctx)
	if err != nil {
		t.Fatalf("begin2: %v", err)
	}
	latest := loadVersion(t, store, "services", "svc-a")
	if err := tx2.Write(ctx, "services", "svc-a", latest, latest+1, payloadValue{Label: "fresh-tx"}); err != nil {
		t.Fatalf("queue fresh write: %v", err)
	}
	if err := tx2.Commit(ctx); err != nil {
		t.Fatalf("fresh transaction commit should succeed: %v", err)
	}
	if got := loadVersion(t, store, "services", "svc-a"); got != latest+1 {
		t.Fatalf("fresh transaction should advance to %d, got %d", latest+1, got)
	}
	if p := loadPayload(t, store, "services", "svc-a"); p.Label != "fresh-tx" {
		t.Fatalf("fresh transaction payload mismatch: got %q, want %q", p.Label, "fresh-tx")
	}
}

// TestCompareAndWriteConcurrentNoLostUpdate runs many concurrent writers all
// racing from the same base version: exactly one should win, the rest must
// observe a version conflict, and no lost update may slip through.
func TestCompareAndWriteConcurrentNoLostUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("concurrency stress in -short")
	}
	store := newTestLocalStore(t)
	ctx := context.Background()

	if err := store.CompareAndWrite(ctx, "services", "svc-race", 0, 1, payloadValue{Label: "seed"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	base := loadVersion(t, store, "services", "svc-race")

	const writers = 32
	var wg sync.WaitGroup
	var wins int64
	var conflicts int64
	var other int64
	wg.Add(writers)
	for i := 0; i < writers; i++ {
		go func(i int) {
			defer wg.Done()
			err := store.CompareAndWrite(ctx, "services", "svc-race", base, base+1, payloadValue{Label: "w"})
			switch {
			case err == nil:
				atomic.AddInt64(&wins, 1)
			case errors.Is(err, RepoErrVersionConflict):
				atomic.AddInt64(&conflicts, 1)
			default:
				atomic.AddInt64(&other, 1)
				t.Logf("writer %d unexpected error: %v", i, err)
			}
		}(i)
	}
	wg.Wait()

	if wins != 1 {
		t.Fatalf("expected exactly one winner, got %d wins", wins)
	}
	if conflicts != writers-1 {
		t.Fatalf("expected %d conflicts, got %d", writers-1, conflicts)
	}
	if other != 0 {
		t.Fatalf("expected no other errors, got %d", other)
	}
	// No lost update: durable version advanced by exactly one step.
	if got := loadVersion(t, store, "services", "svc-race"); got != base+1 {
		t.Fatalf("lost update: durable version %d, want %d", got, base+1)
	}
}

// --- in-memory store tests ---

func TestMemoryStoreCompareAndSaveRejectsStaleSnapshot(t *testing.T) {
	store := NewRepoMemoryStore()

	if err := store.CompareAndSave("services", "svc-a", 0, 1, payloadValue{Label: "v1"}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	entry, ok, err := store.Load("services", "svc-a")
	if err != nil || !ok {
		t.Fatalf("load: ok=%v err=%v", ok, err)
	}
	base := entry.Version

	// First writer on the current base wins.
	if err := store.CompareAndSave("services", "svc-a", base, base+1, payloadValue{Label: "v2"}); err != nil {
		t.Fatalf("first write should succeed: %v", err)
	}

	// Stale writer on the old base must be rejected.
	if err := store.CompareAndSave("services", "svc-a", base, base+1, payloadValue{Label: "stale"}); !errors.Is(err, RepoErrVersionConflict) {
		t.Fatalf("stale write should return version conflict, got %v", err)
	}

	// Durable entry must remain v2.
	entry, _, _ = store.Load("services", "svc-a")
	if entry.Version != base+1 {
		t.Fatalf("lost update in memory store: durable %d, want %d", entry.Version, base+1)
	}

	// A fresh write on the latest version still succeeds.
	if err := store.CompareAndSave("services", "svc-a", base+1, base+2, payloadValue{Label: "fresh"}); err != nil {
		t.Fatalf("fresh write should succeed: %v", err)
	}
}

func TestMemoryStoreCreateGuardsExisting(t *testing.T) {
	store := NewRepoMemoryStore()

	if err := store.CompareAndSave("services", "svc-a", 0, 1, payloadValue{Label: "first"}); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if err := store.CompareAndSave("services", "svc-a", 0, 1, payloadValue{Label: "second"}); !errors.Is(err, RepoErrVersionConflict) {
		t.Fatalf("duplicate create should conflict, got %v", err)
	}
}

func TestMemoryStoreConcurrentNoLostUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("concurrency stress in -short")
	}
	store := NewRepoMemoryStore()

	if err := store.CompareAndSave("services", "svc-race", 0, 1, payloadValue{Label: "seed"}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	entry, _, _ := store.Load("services", "svc-race")
	base := entry.Version

	const writers = 32
	var wg sync.WaitGroup
	var wins, conflicts, other int64
	wg.Add(writers)
	for i := 0; i < writers; i++ {
		go func() {
			defer wg.Done()
			err := store.CompareAndSave("services", "svc-race", base, base+1, payloadValue{Label: "w"})
			switch {
			case err == nil:
				atomic.AddInt64(&wins, 1)
			case errors.Is(err, RepoErrVersionConflict):
				atomic.AddInt64(&conflicts, 1)
			default:
				atomic.AddInt64(&other, 1)
			}
		}()
	}
	wg.Wait()

	if wins != 1 {
		t.Fatalf("expected exactly one winner, got %d", wins)
	}
	if conflicts != writers-1 {
		t.Fatalf("expected %d conflicts, got %d", writers-1, conflicts)
	}
	if other != 0 {
		t.Fatalf("expected no other errors, got %d", other)
	}
	entry, _, _ = store.Load("services", "svc-race")
	if entry.Version != base+1 {
		t.Fatalf("lost update: durable %d, want %d", entry.Version, base+1)
	}
}

// TestRepoIsConflictHelper verifies the public helper recognises the unified
// conflict sentinel, including through wrapped errors.
func TestRepoIsConflictHelper(t *testing.T) {
	store := newTestLocalStore(t)
	ctx := context.Background()
	if err := store.CompareAndWrite(ctx, "services", "svc-a", 0, 1, payloadValue{}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// A wrap chain should still satisfy errors.Is for the helper.
	wrapped := fmt.Errorf("transport framing: %w", RepoErrVersionConflict)
	if !RepoIsConflict(wrapped) {
		t.Fatalf("RepoIsConflict failed to detect wrapped conflict")
	}
	// domain.ErrVersionConflict is the same sentinel as RepoErrVersionConflict.
	if !RepoIsConflict(domain.ErrVersionConflict) {
		t.Fatalf("domain.ErrVersionConflict should be recognised as a repo conflict")
	}
}
