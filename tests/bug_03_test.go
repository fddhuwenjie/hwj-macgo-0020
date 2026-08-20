package tests

import (
	"encoding/json"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/recovery"
)

func TestBug03ReopenRejectsStaleProbeGeneration(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	payload, _ := json.Marshal(map[string]any{"generation": 1, "state": "half_open"})
	records := []recovery.LogRecord{{Sequence: 7, Version: 11, Length: len(payload), Payload: payload}}
	records[0].Checksum = recovery.Checksum(records[0].Sequence, records[0].Version, records[0].Length, records[0].Payload)
	data, _ := json.Marshal(records)
	replayed, err := recovery.ReplayJSON(data)
	if err != nil { t.Fatalf("replay: %v", err) }
	if replayed.Records[0].Version != 11 {
		t.Fatalf("recovered record lost persisted generation/version: got %d", replayed.Records[0].Version)
	}
	gen := domain.StateGeneration{Number: 2, State: domain.StateHalfOpen, StartedAt: now, UpdatedAt: now}
	sample := domain.ResultSample{Generation: 1, Consumed: false}
	stale, err := domain.ValidateStaleSampleIsolation(domain.CrossEntityContext{Generation: gen, Samples: []domain.ResultSample{sample}, Now: now})
	if err != nil { t.Fatalf("validate stale sample: %v", err) }
	if stale != 0 { t.Fatalf("stale pre-restart sample was accepted for current generation: count=%d", stale) }
}
