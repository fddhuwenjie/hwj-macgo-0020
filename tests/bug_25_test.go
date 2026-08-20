package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/domain"
)

func TestBug25ForcedIsolationInvalidatesRecoveryPlan(t *testing.T) {
	if !application.ForcedIsolationInvalidatesGeneration(1, 2) {
		t.Fatalf("forced isolation did not invalidate prior generation")
	}
	if application.RecoveryPlanStillValid(1, 2, true) {
		t.Fatalf("old recovery plan survived forced isolation")
	}
	if domain.StaleProbeMayAppendHistory(1, 2) {
		t.Fatalf("stale probe appended new transition history")
	}
}
