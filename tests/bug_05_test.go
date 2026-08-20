package tests

import (
	"encoding/json"
	"testing"
	"time"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/recovery"
)

func TestBug05RollingWindowDoesNotReuseOldSamples(t *testing.T) {
	start := time.Unix(1700000000, 0).UTC()
	boundary := start.Add(10 * time.Minute)
	oldWindow, _ := domain.NewObservationWindow(start, boundary, 1)
	newWindow, _ := domain.NewObservationWindow(boundary, boundary.Add(10*time.Minute), 2)
	if newWindow.Contains(boundary) {
		t.Fatal("rollover boundary sample was accepted by the new generation")
	}
	if newWindow.Active(boundary) {
		t.Fatal("new window became active before the old boundary was closed")
	}
	if !oldWindow.Contains(boundary) { t.Fatal("control: old window lost its final sample") }
	payload := []byte("tail")
	records := []recovery.LogRecord{{Sequence: 4, Version: 1, Length: len(payload), Payload: payload}, {Sequence: 4, Version: 1, Length: len(payload), Payload: payload}}
	for i := range records { records[i].Checksum = recovery.Checksum(records[i].Sequence, records[i].Version, records[i].Length, records[i].Payload) }
	data, _ := json.Marshal(records)
	if _, err := recovery.ReplayJSON(data); err == nil { t.Fatal("duplicate tail record was replayed twice") }
}
