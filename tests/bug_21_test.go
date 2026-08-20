package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/recovery"
)

func TestBug21RecoveredPermitCannotTouchNewGeneration(t *testing.T) {
	if recovery.RecoveredPermitValid(1, 2, true) {
		t.Fatalf("old-generation permit was restored as valid")
	}
	if application.ProbePermitVersionAllowed(1, 2) {
		t.Fatalf("old-generation permit crossed application boundary")
	}
	if !recovery.RecoveredPermitValid(2, 2, true) || !application.ProbePermitVersionAllowed(2, 2) {
		t.Fatalf("current-generation permit was rejected")
	}
}
