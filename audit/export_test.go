package audit

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

// helperEvents builds a small chain: one failure followed by one success,
// written through the same Seal path (Append) used by the real audit log.
func helperEvents(t *testing.T) []Event {
	t.Helper()
	chain := NewChain()
	var events []Event
	for _, op := range []struct {
		operation string
		success   bool
		reason    string
	}{
		{"probe", false, "upstream 5xx"},
		{"recover", true, ""},
	} {
		ev := NewEvent(op.operation, op.success)
		ev.Reason = op.reason
		ev.Entity = "billing-api"
		ev.Details = map[string]string{"region": "us-east-1"}
		ev.Timestamp = time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC).Add(time.Duration(len(events)) * time.Second)
		sealed, err := chain.Append(ev)
		if err != nil {
			t.Fatalf("append %q: %v", op.operation, err)
		}
		events = append(events, sealed)
	}
	return events
}

// TestVerifyExportAcceptsUntamperedArchive is the regression baseline: a
// normally exported chain, untouched, must verify end-to-end. It guards
// against the fix over-tightening and rejecting legitimate archives.
func TestVerifyExportAcceptsUntamperedArchive(t *testing.T) {
	events := helperEvents(t)
	var buf bytes.Buffer
	if err := ExportJSONL(&buf, events); err != nil {
		t.Fatalf("export: %v", err)
	}
	got, err := VerifyExport(&buf)
	if err != nil {
		t.Fatalf("untampered archive rejected: %v", err)
	}
	if len(got) != len(events) {
		t.Fatalf("decoded %d events, want %d", len(got), len(events))
	}
	// The first event is the recorded failure: it must survive the round-trip
	// unchanged, i.e. the outcome must not have flipped to success.
	if got[0].Success != false {
		t.Fatalf("first event outcome flipped after round-trip: got success=%v", got[0].Success)
	}
}

// TestVerifyExportRejectsTamperedOutcome reproduces the reported audit-tamper
// vector: a failed operation whose Success, Reason and Details are rewritten to
// success, while the chain linkage fields (sequence, prev_hash) and the hash
// are left exactly as the writer sealed them. Before the fix, the hash omitted
// Success/Reason/Details so this archive still verified — and downstream
// reports then counted the failure as a success. After the fix the hash covers
// every audit-semantic field, so Verify must reject it.
func TestVerifyExportRejectsTamperedOutcome(t *testing.T) {
	events := helperEvents(t)

	// Tamper with the semantics of the first (failing) event only: flip its
	// outcome, rewrite the reason and details, and update Details so it looks
	// like a successful probe. Leave Hash/PrevHash/Sequence untouched, exactly
	// as a silent archive edit would.
	events[0].Success = true
	events[0].Reason = "ok"
	events[0].Details = map[string]string{"region": "us-east-1", "latency_ms": "12"}

	var buf bytes.Buffer
	if err := ExportJSONL(&buf, events); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := VerifyExport(&buf); err == nil {
		t.Fatalf("tampered archive verified as valid; outcome rewrite was not detected")
	} else if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("expected ErrHashMismatch for tampered outcome, got %v", err)
	}
}

// TestVerifyExportRejectsTamperedReason ensures a reason-only edit (the other
// field called out in the report) is also caught, not just the boolean flip.
func TestVerifyExportRejectsTamperedReason(t *testing.T) {
	events := helperEvents(t)
	events[0].Reason = "sanitized"

	var buf bytes.Buffer
	if err := ExportJSONL(&buf, events); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := VerifyExport(&buf); err == nil {
		t.Fatalf("tampered archive verified as valid; reason rewrite was not detected")
	} else if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("expected ErrHashMismatch for tampered reason, got %v", err)
	}
}

// TestVerifyRejectsTamperedDetails confirms the details map — the third tampered
// field in the report — is covered by the hash too.
func TestVerifyRejectsTamperedDetails(t *testing.T) {
	events := helperEvents(t)
	events[0].Details["injected"] = "forged"

	var buf bytes.Buffer
	if err := ExportJSONL(&buf, events); err != nil {
		t.Fatalf("export: %v", err)
	}
	if _, err := VerifyExport(&buf); err == nil {
		t.Fatalf("tampered archive verified as valid; details rewrite was not detected")
	} else if !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("expected ErrHashMismatch for tampered details, got %v", err)
	}
}

// TestComputeHashCoversSemantics is a focused unit check on the root cause:
// ComputeHash must change whenever any audit-semantic field changes, with the
// linkage held constant. This pins the hash contract directly.
func TestComputeHashCoversSemantics(t *testing.T) {
	base := Event{
		Sequence:  7,
		Timestamp: time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC),
		Operation: "probe",
		Entity:    "billing-api",
		PrevHash:  "deadbeef",
		Success:   false,
		Reason:    "upstream 5xx",
		Details:   map[string]string{"region": "us-east-1"},
	}
	want, err := base.ComputeHash()
	if err != nil {
		t.Fatalf("compute base hash: %v", err)
	}

	cases := []struct {
		name string
		mut  func(Event) Event
	}{
		{"success", func(e Event) Event { e.Success = true; return e }},
		{"reason", func(e Event) Event { e.Reason = "ok"; return e }},
		{"details_value", func(e Event) Event { e.Details = map[string]string{"region": "eu-west-1"}; return e }},
		{"details_key", func(e Event) Event { e.Details = map[string]string{"zone": "us-east-1"}; return e }},
		{"details_added", func(e Event) Event {
			e.Details = map[string]string{"region": "us-east-1", "latency_ms": "12"}
			return e
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.mut(base).ComputeHash()
			if err != nil {
				t.Fatalf("compute mutated hash: %v", err)
			}
			if got == want {
				t.Fatalf("%s change did not alter hash; semantic field not covered", tc.name)
			}
		})
	}
}
