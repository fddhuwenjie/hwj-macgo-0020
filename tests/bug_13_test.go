package tests

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/domain"
)

func TestBug13IsolationAndProbeShareOneVersion(t *testing.T) {
	gate := &application.VersionGate{Version: 7}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var winners atomic.Int32
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			if gate.TryCommit(7) {
				winners.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatalf("competing transitions committed %d winners", winners.Load())
	}
	now := time.Now().UTC()
	q, err := domain.NewForcedQuarantine("q-13", "dns", "operator", "ops", 3, now, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !domain.RevokeMatchesVersion(q, q.Version) {
		t.Fatalf("audit/revoke version did not match effective snapshot")
	}
}
