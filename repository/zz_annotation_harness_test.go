package repository_test

import (
    "context"
    "errors"
    "testing"

    "hwj-macgo-0020/domain"
    "hwj-macgo-0020/repository"
)

type bug21Object struct {
    Name string `json:"name"`
}

func bug21Store(t *testing.T) *repository.RepoLocalStore {
    t.Helper()
    options := repository.RepoLocalOptionsDefault()
    options.Root = t.TempDir()
    store, err := repository.NewRepoLocalStore(options)
    if err != nil { t.Fatalf("new local store: %v", err) }
    return store
}

func TestBug21TriggerClosedStoreRejectsReadsWithDistinctError(t *testing.T) {
    ctx := context.Background()
    store := bug21Store(t)
    if err := store.Create(ctx, "services", "billing-edge", 7, bug21Object{Name: "durable-old-value"}); err != nil {
        t.Fatalf("seed object: %v", err)
    }
    if err := store.Close(); err != nil { t.Fatalf("close store: %v", err) }

    target := bug21Object{Name: "caller-sentinel"}
    err := store.Read(ctx, "services", "billing-edge", &target)
    if !errors.Is(err, repository.RepoErrClosed) {
        t.Errorf("closed read error = %v, want RepoErrClosed", err)
    }
    if errors.Is(repository.ErrNotFound, domain.ErrInvalidState) {
        t.Errorf("NotFound and InvalidState share one error identity")
    }
    if target.Name != "caller-sentinel" {
        t.Errorf("closed read touched caller target: got %q", target.Name)
    }

    version, exists, err := store.ReadVersion(ctx, "services", "billing-edge")
    if !errors.Is(err, repository.RepoErrClosed) {
        t.Errorf("closed version read error = %v, want RepoErrClosed", err)
    }
    if version != 0 || exists {
        t.Errorf("closed version read exposed object metadata: version=%d exists=%v", version, exists)
    }
}

func TestBug21ControlOpenStoreReadAndVersionRemainAvailable(t *testing.T) {
    ctx := context.Background()
    store := bug21Store(t)
    if err := store.Create(ctx, "services", "catalog-edge", 3, bug21Object{Name: "current"}); err != nil {
        t.Fatalf("create open-store object: %v", err)
    }
    var target bug21Object
    if err := store.Read(ctx, "services", "catalog-edge", &target); err != nil {
        t.Fatalf("read open store: %v", err)
    }
    if target.Name != "current" { t.Fatalf("open-store payload = %q, want current", target.Name) }
    version, exists, err := store.ReadVersion(ctx, "services", "catalog-edge")
    if err != nil { t.Fatalf("read open-store version: %v", err) }
    if version != 3 || !exists { t.Fatalf("open-store version=%d exists=%v, want 3/true", version, exists) }
}
