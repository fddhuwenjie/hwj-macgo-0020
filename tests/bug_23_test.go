package tests

import (
	"testing"

	"hwj-macgo-0020/domain"
	"hwj-macgo-0020/query"
	"hwj-macgo-0020/repository"
)

func TestBug23ClockRollbackKeepsWindowOwnership(t *testing.T) {
	if domain.WindowOwnsSequence(2, 1) {
		t.Fatalf("old-window sample moved into current window")
	}
	seen := map[string]struct{}{"sample-1": {}}
	if query.ConsumeSampleOnce(seen, "sample-1") {
		t.Fatalf("historical sample was consumed twice")
	}
	codec := repository.NewRepoCodec()
	data, err := codec.Marshal(map[string]int64{"window_sequence": 2})
	if err != nil {
		t.Fatalf("marshal window sequence: %v", err)
	}
	if got := codec.RestoreWindowSequence(data); got != 2 {
		t.Fatalf("window sequence was not restored: %d", got)
	}
}
