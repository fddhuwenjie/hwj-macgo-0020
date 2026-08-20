package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/domain"
)

func TestBug17WindowThresholdUsesCurrentSamples(t *testing.T) {
	samples := []domain.ResultSample{
		{Generation: 1}, {Generation: 1}, {Generation: 1},
		{Generation: 2}, {Generation: 2},
	}
	if got := domain.CurrentWindowSampleCount(samples, 2); got != 2 {
		t.Fatalf("current window count included old samples: got %d", got)
	}
	if got := application.WindowThresholdDecision(2, 3, "open"); got != "hold" {
		t.Fatalf("threshold reused prior decision: got %q", got)
	}
	if got := application.WindowThresholdDecision(3, 3, "open"); got != "eligible" {
		t.Fatalf("threshold did not become eligible: got %q", got)
	}
}
