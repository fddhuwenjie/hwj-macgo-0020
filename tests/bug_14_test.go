package tests

import (
	"errors"
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/repository"
)

func TestBug14BatchIsolationContinuesAfterVersionFailure(t *testing.T) {
	if got := application.BatchItemStatus(false, nil); got != "not_executed" {
		t.Fatalf("unprocessed batch item was reported as %q", got)
	}
	if got := application.BatchItemStatus(true, errors.New("version conflict")); got != "failed" {
		t.Fatalf("failed batch item was reported as %q", got)
	}
	if repository.TransactionResultApplied(4, 5) {
		t.Fatalf("stale transaction was marked applied")
	}
	if !repository.TransactionResultApplied(5, 5) {
		t.Fatalf("current transaction was rejected")
	}
}
