package tests

import (
	"os"
	"path/filepath"
	"testing"

	"hwj-macgo-0020/recovery"
)

func TestBug04SnapshotFailureKeepsCircuitState(t *testing.T) {
	dir := t.TempDir()
	m, err := recovery.NewSnapshotManager(dir, "circuit", 3)
	if err != nil { t.Fatal(err) }
	if _, err = m.Save(map[string]any{"state": "open", "version": 2}, 2); err != nil { t.Fatal(err) }
	path := filepath.Join(dir, "circuit-00000000000000000002.snap")
	raw, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
	if len(raw) < 20 { t.Fatal("snapshot unexpectedly short") }
	raw[len(raw)-10] ^= 0x1
	if err = os.WriteFile(path, raw, 0o640); err != nil { t.Fatal(err) }
	if _, _, err = m.Latest(); err == nil {
		t.Fatal("corrupted snapshot was accepted after failed persistence")
	}
}
