package domain

import (
	"testing"
	"time"
)

func TestRecordSuccessResetsConsecutiveFailures(t *testing.T) {
	now := time.Date(2026, 8, 23, 0, 0, 0, 0, time.UTC)
	svc := MustNewServiceID("payments-api")
	gen, err := NewStateGeneration("gen-payments-api-1", svc, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		gen.RecordFailure(now.Add(time.Duration(i) * time.Second))
	}
	if gen.ConsecFailures != 3 {
		t.Fatalf("expected three consecutive failures, got %d", gen.ConsecFailures)
	}
	gen.RecordSuccess(now.Add(3 * time.Second))
	if gen.ConsecFailures != 0 {
		t.Fatalf("success observation must reset consecutive failures: got %d", gen.ConsecFailures)
	}
	gen.RecordFailure(now.Add(4 * time.Second))
	if gen.ConsecFailures != 1 {
		t.Fatalf("failure after reset must start from one: got %d", gen.ConsecFailures)
	}
}
