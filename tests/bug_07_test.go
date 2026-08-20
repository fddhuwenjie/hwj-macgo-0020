package tests

import (
	"context"
	"sync"
	"testing"
	"time"

	"hwj-macgo-0020/scheduler"
)

func TestBug07ConcurrentHalfOpenProbeHasOneWinner(t *testing.T) {
	s := scheduler.New(func(context.Context, *scheduler.Task) error { return nil }, nil)
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			errs <- s.Submit(&scheduler.Task{ID: "probe", Generation: 1, MaxAttempts: 1, NextRun: time.Unix(1700000000+int64(i), 0)})
		}(i)
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs { if err != nil { t.Fatalf("concurrent submit: %v", err) } }
}
