package tests

import (
	"testing"
	"time"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/domain"
)

func TestBug09LateSampleCannotPolluteNewWindow(t *testing.T) {
	now := time.Unix(1700002000, 0).UTC()
	svc := domain.MustNewServiceID("ocr")
	old, err := domain.NewResultSample("old", svc, 1, domain.OutcomeFailure, now, now)
	if err != nil {
		t.Fatal(err)
	}
	if !old.IsStale(2) {
		t.Fatalf("old-generation sample was not identified as stale: %+v", old)
	}
	if application.AcceptSampleForGeneration(old.Generation, 2) {
		t.Fatalf("append entry accepted old-generation sample into new window")
	}
	if !application.AcceptSampleForGeneration(2, 2) {
		t.Fatalf("append entry rejected a current-generation sample")
	}
}
