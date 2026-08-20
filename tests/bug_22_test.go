package tests

import (
	"testing"

	"hwj-macgo-0020/journal"
	"hwj-macgo-0020/recovery"
)

func TestBug22FailedSnapshotCannotTruncateValidLog(t *testing.T) {
	if recovery.SnapshotCandidateComplete(".snapshot-0002.tmp") {
		t.Fatalf("temporary snapshot was selected")
	}
	if !journal.ReplayPreservesCompletePrefix(4, true) {
		t.Fatalf("valid journal prefix was not preserved")
	}
	if got := recovery.SafeTruncateOffset(128, 256); got != 128 {
		t.Fatalf("safe truncation discarded valid prefix: %d", got)
	}
}
