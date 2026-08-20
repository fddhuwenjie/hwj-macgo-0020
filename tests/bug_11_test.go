package tests

import (
	"testing"
	"time"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/scheduler"
)

func TestBug11FailureStreakStopsAtWindowBoundary(t *testing.T) {
	start := time.Unix(1700003000, 0).UTC()
	first, err := domain.NewObservationWindow(start, start.Add(10*time.Second), 1)
	if err != nil {
		t.Fatal(err)
	}
	second, err := domain.NewObservationWindow(start.Add(10*time.Second), start.Add(20*time.Second), 2)
	if err != nil {
		t.Fatal(err)
	}
	if domain.SampleBelongsToWindow(second, first.Generation, second.Start) {
		t.Fatalf("previous-generation failure streak crossed the window boundary")
	}
	if !domain.SampleBelongsToWindow(second, second.Generation, second.Start) {
		t.Fatalf("current-generation boundary sample was rejected")
	}

	task := scheduler.Task{ID: "recover-11", Generation: 2, Status: scheduler.StatusSucceeded, MaxAttempts: 3}
	if !scheduler.IsIdempotentRecovery(task, "failure-streak") {
		t.Fatalf("terminal recovery task was not treated idempotently")
	}
	reasons := application.RecoveryReasonOnce([]string{"failure-streak"}, "failure-streak")
	if len(reasons) != 1 {
		t.Fatalf("duplicate recovery reason appended: %v", reasons)
	}
}
