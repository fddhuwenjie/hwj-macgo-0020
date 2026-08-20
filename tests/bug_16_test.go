package tests

import (
	"context"
	"errors"
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/recovery"
	"hwj-macgo-0020/repository"
)

func TestBug16CancelledTransitionIsNotRecovered(t *testing.T) {
	if err := application.PreserveCancellation(context.Canceled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation identity lost: %v", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if repository.ShouldWriteAfterCancel(cancelled) {
		t.Fatalf("cancelled transaction was allowed to write snapshot")
	}
	if recovery.ReplayConfirmed(false) {
		t.Fatalf("unconfirmed transition was recovered")
	}
	if !recovery.ReplayConfirmed(true) {
		t.Fatalf("confirmed transition was rejected")
	}
}
