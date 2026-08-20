package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/scheduler"
)

func TestBug19TerminalTaskNotRescheduledAfterRestart(t *testing.T) {
	if scheduler.ShouldRescheduleTerminal(true) {
		t.Fatalf("terminal task was rescheduled")
	}
	if application.RecoveryQueueMarker(true, true) {
		t.Fatalf("terminal pending marker was restored")
	}
	if !application.RecoveryQueueMarker(false, true) {
		t.Fatalf("active pending marker was lost")
	}
}
