package tests

import (
	"encoding/json"
	"testing"
	"time"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/repository"
)

func TestBug08CloseReleasesProbeAcrossRestart(t *testing.T) {
	now := time.Unix(1700001000, 0).UTC()
	svc := domain.MustNewServiceID("mail-delivery")
	permit, err := domain.NewHalfOpenPermit("lease-old", svc, 1, now, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if err := permit.Acquire(now); err != nil {
		t.Fatal(err)
	}

	closed := application.ReleasePermitsOnClose(domain.StateClosed, []domain.HalfOpenPermit{permit}, now.Add(time.Second))
	if len(closed) != 1 || closed[0].State == domain.PermitPending || closed[0].State == domain.PermitActive {
		t.Fatalf("close retained active probe lease: %+v", closed)
	}

	store := repository.NewRepoMemoryStore()
	payload, _ := json.Marshal(repository.PersistedPermitState{State: "closed", Generation: 1, Permits: closed})
	if err := store.Save("aggregate", "mail-delivery", 2, json.RawMessage(payload)); err != nil {
		t.Fatal(err)
	}
	entry, ok, err := store.Load("aggregate", "mail-delivery")
	if err != nil || !ok {
		t.Fatalf("load persisted state: ok=%v err=%v", ok, err)
	}
	restored, err := repository.RestorePermits(entry, 2, "half_open")
	if err != nil {
		t.Fatal(err)
	}
	if len(restored) != 0 {
		t.Fatalf("restarted generation reused old closed lease: %+v", restored)
	}

	// A current-generation half-open lease remains eligible after restart.
	current, err := domain.NewHalfOpenPermit("lease-new", svc, 2, now, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	payload, _ = json.Marshal(repository.PersistedPermitState{State: "half_open", Generation: 2, Permits: []domain.HalfOpenPermit{current}})
	if err := store.Save("aggregate", "mail-delivery", 3, json.RawMessage(payload)); err != nil {
		t.Fatal(err)
	}
	entry, _, _ = store.Load("aggregate", "mail-delivery")
	restored, err = repository.RestorePermits(entry, 2, "half_open")
	if err != nil || len(restored) != 1 || restored[0].ID != "lease-new" {
		t.Fatalf("current lease not restored: %+v err=%v", restored, err)
	}
}
