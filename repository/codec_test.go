package repository

import (
	"bytes"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
)

func TestRepoCodecRoundTripPreservesAllPermitStates(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	expiry := now.Add(time.Minute)
	svcID := domain.MustNewServiceID("payments-api")
	codec := NewRepoCodec()
	original := &domain.CircuitAggregate{
		ServiceID: svcID,
		Permits: []domain.HalfOpenPermit{
			mustPermit(t, "pmt-pending", svcID, 1, now, expiry, domain.PermitPending),
			mustPermit(t, "pmt-active", svcID, 1, now, expiry, domain.PermitActive),
			mustPermit(t, "pmt-consumed", svcID, 1, now, expiry, domain.PermitConsumed),
			mustPermit(t, "pmt-expired", svcID, 1, now, expiry, domain.PermitExpired),
			mustPermit(t, "pmt-revoked", svcID, 1, now, expiry, domain.PermitRevoked),
		},
		Version:   3,
		CreatedAt: now,
		UpdatedAt: now,
	}
	data, err := codec.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var loaded domain.CircuitAggregate
	if err := codec.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(loaded.Permits) != len(original.Permits) {
		t.Fatalf("permit count: got %d want %d", len(loaded.Permits), len(original.Permits))
	}
	for i, want := range original.Permits {
		got := loaded.Permits[i]
		if got.State != want.State {
			t.Fatalf("permit %s state: got %s want %s", want.ID, got.State, want.State)
		}
		switch got.State {
		case domain.PermitConsumed, domain.PermitExpired, domain.PermitRevoked:
			if got.ResolvedAt.IsZero() {
				t.Fatalf("permit %s %s: ResolvedAt must survive round-trip", got.ID, got.State)
			}
		}
	}
}

func TestRepoCodecDoesNotResurrectRevokedPermits(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	expiry := now.Add(time.Minute)
	svcID := domain.MustNewServiceID("payments-api")
	codec := NewRepoCodec()
	original := &domain.CircuitAggregate{
		ServiceID: svcID,
		Permits: []domain.HalfOpenPermit{
			mustPermit(t, "pmt-revoked", svcID, 1, now, expiry, domain.PermitRevoked),
		},
		Version:   4,
		CreatedAt: now,
		UpdatedAt: now,
	}
	data, err := codec.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var loaded domain.CircuitAggregate
	if err := codec.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if loaded.Permits[0].State != domain.PermitRevoked {
		t.Fatalf("revoked permit resurrected as %s", loaded.Permits[0].State)
	}
	if loaded.Permits[0].ResolvedAt.IsZero() {
		t.Fatal("revoked permit lost its terminal timestamp on load")
	}
	// Revoked permits must not count toward active capacity after recovery.
	loaded.Generation.Number = 1
	if active := loaded.ActivePermitCount(); active != 0 {
		t.Fatalf("revoked permit counted as active after recovery: %d", active)
	}
}

func mustPermit(t *testing.T, id string, svcID domain.ServiceID, gen int64, now, expiry time.Time, state domain.PermitState) domain.HalfOpenPermit {
	t.Helper()
	p, err := domain.NewHalfOpenPermit(id, svcID, gen, now, expiry)
	if err != nil {
		t.Fatalf("new permit: %v", err)
	}
	switch state {
	case domain.PermitActive:
		if err := p.Acquire(now); err != nil {
			t.Fatalf("acquire: %v", err)
		}
	case domain.PermitConsumed:
		if err := p.Acquire(now); err != nil {
			t.Fatalf("acquire: %v", err)
		}
		if err := p.Consume("r-"+id, now); err != nil {
			t.Fatalf("consume: %v", err)
		}
	case domain.PermitExpired:
		if err := p.Expire(now); err != nil {
			t.Fatalf("expire: %v", err)
		}
	case domain.PermitRevoked:
		if err := p.Acquire(now); err != nil {
			t.Fatalf("acquire: %v", err)
		}
		if err := p.Revoke(now); err != nil {
			t.Fatalf("revoke: %v", err)
		}
	}
	return p
}

func TestRepoCodecUnmarshalEmptyIsNilSafe(t *testing.T) {
	codec := NewRepoCodec()
	var agg domain.CircuitAggregate
	if err := codec.Unmarshal(bytes.Repeat([]byte{' '}, 4), &agg); err != nil {
		t.Fatalf("empty input should be a no-op, got: %v", err)
	}
}
