package domain

import (
	"errors"
	"testing"
	"time"
)

func TestPermitRevokeIsTerminalWithResolvedAt(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	expiry := now.Add(time.Minute)
	svcID := MustNewServiceID("payments-api")
	permit, err := NewHalfOpenPermit("pmt-1", svcID, 1, now, expiry)
	if err != nil {
		t.Fatalf("new permit: %v", err)
	}
	if err := permit.Acquire(now); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := permit.Revoke(now); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if permit.State != PermitRevoked {
		t.Fatalf("state want revoked, got %s", permit.State)
	}
	if permit.ResolvedAt.IsZero() {
		t.Fatal("ResolvedAt must be set when revoked so the terminal time is durable")
	}
	if !permit.ResolvedAt.Equal(now) {
		t.Fatalf("ResolvedAt = %v, want %v", permit.ResolvedAt, now)
	}
}

func TestPermitRevokeRejectsTerminalStates(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	expiry := now.Add(time.Minute)
	svcID := MustNewServiceID("payments-api")
	cases := []struct {
		name    string
		mutate  func(*HalfOpenPermit) error
		termErr error
	}{
		{name: "consumed", mutate: func(p *HalfOpenPermit) error { return p.Consume("r1", now) }, termErr: ErrPermitTerminal},
		{name: "expired", mutate: func(p *HalfOpenPermit) error { return p.Expire(now) }, termErr: ErrPermitTerminal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := NewHalfOpenPermit("pmt-"+tc.name, svcID, 1, now, expiry)
			if err != nil {
				t.Fatalf("new permit: %v", err)
			}
			if err := p.Acquire(now); err != nil {
				t.Fatalf("acquire: %v", err)
			}
			if err := tc.mutate(&p); err != nil {
				t.Fatalf("mutate: %v", err)
			}
			if err := p.Revoke(now); !errors.Is(err, tc.termErr) {
				t.Fatalf("revoke on %s: got %v, want %v", tc.name, err, tc.termErr)
			}
		})
	}
}

func TestPermitRevokeIsIdempotent(t *testing.T) {
	now := time.Date(2026, 8, 23, 12, 0, 0, 0, time.UTC)
	expiry := now.Add(time.Minute)
	svcID := MustNewServiceID("payments-api")
	p, err := NewHalfOpenPermit("pmt-2", svcID, 1, now, expiry)
	if err != nil {
		t.Fatalf("new permit: %v", err)
	}
	if err := p.Acquire(now); err != nil {
		t.Fatalf("acquire: %v", err)
	}
	if err := p.Revoke(now); err != nil {
		t.Fatalf("first revoke: %v", err)
	}
	resolvedAt := p.ResolvedAt
	if err := p.Revoke(now.Add(time.Second)); !errors.Is(err, ErrPermitTerminal) {
		t.Fatalf("second revoke: got %v, want %v", err, ErrPermitTerminal)
	}
	if !p.ResolvedAt.Equal(resolvedAt) {
		t.Fatal("second revoke must not overwrite the durable terminal timestamp")
	}
}
