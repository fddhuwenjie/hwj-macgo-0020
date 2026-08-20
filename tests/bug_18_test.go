package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/query"
)

func TestBug18PointInTimeStateUsesOneSnapshot(t *testing.T) {
	states := []query.PointInTimeState{{Version: 7, State: "open", Reason: "failure", Deadline: 99}, {Version: 8, State: "recovering", Reason: "manual", Deadline: 120}}
	got := query.OneSnapshot(states)
	if got.Version != 8 || got.State != "recovering" || got.Reason != "manual" || got.Deadline != 120 {
		t.Fatalf("query mixed fields from different snapshots: %+v", got)
	}
	if application.ProbeVersionUsable(7, 8) {
		t.Fatalf("stale query version was accepted for probe")
	}
	if !application.ProbeVersionUsable(8, 8) {
		t.Fatalf("current query version was rejected")
	}
}
