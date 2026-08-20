package tests

import (
	"testing"

	"hwj-macgo-0020/audit"
	"hwj-macgo-0020/query"
)

func TestBug20AuditAndQueryResultsAreDeepCopied(t *testing.T) {
	original := audit.Event{Details: map[string]string{"risk": "high"}}
	exported := audit.CloneEventForExport(original)
	exported.Details["risk"] = "low"
	if original.Details["risk"] != "high" {
		t.Fatalf("audit export aliased internal details: %#v", original.Details)
	}

	events := []audit.Event{original}
	snapshot := audit.StableEventSnapshot(events)
	snapshot[0].Details["risk"] = "critical"
	if events[0].Details["risk"] != "high" {
		t.Fatalf("audit snapshot aliased chain event: %#v", events[0].Details)
	}

	internalLabels := map[string]string{"state": "open"}
	labels := query.CloneQueryLabels(internalLabels)
	labels["state"] = "quarantined"
	if internalLabels["state"] != "open" {
		t.Fatalf("query result was not isolated: %#v", internalLabels)
	}
}
