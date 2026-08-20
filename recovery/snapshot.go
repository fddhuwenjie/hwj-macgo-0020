package recovery

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// SnapshotCandidateComplete reports whether a candidate filename is a
// completed snapshot rather than a temporary write.
func SnapshotCandidateComplete(name string) bool {
	return strings.HasSuffix(name, ".snap") && !strings.HasSuffix(name, ".tmp")
}

// SnapshotMetadata describes a stored snapshot file.
type SnapshotMetadata struct {
	Sequence  uint64    `json:"sequence"`
	CreatedAt time.Time `json:"created_at"`
	Checksum  string    `json:"checksum"`
}

// SnapshotManager performs atomic snapshot rotation and loads the latest snapshot.
type SnapshotManager struct {
	Dir          string
	Prefix       string
	MaxSnapshots int

	mu sync.Mutex
}

// NewSnapshotManager creates a SnapshotManager and ensures its directory exists.
func NewSnapshotManager(dir, prefix string, maxSnapshots int) (*SnapshotManager, error) {
	if maxSnapshots <= 0 {
		maxSnapshots = 5
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("recovery: create snapshot dir: %w", err)
	}
	return &SnapshotManager{Dir: dir, Prefix: prefix, MaxSnapshots: maxSnapshots}, nil
}

// Save writes a snapshot atomically and rotates old files.
func (m *SnapshotManager) Save(payload interface{}, sequence uint64) (SnapshotMetadata, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := json.Marshal(payload)
	if err != nil {
		return SnapshotMetadata{}, fmt.Errorf("recovery: marshal snapshot: %w", err)
	}
	metadata := SnapshotMetadata{Sequence: sequence, CreatedAt: time.Now()}
	metadata.Checksum = Checksum(sequence, 0, len(data), data)
	fileData, err := json.Marshal(struct {
		Metadata SnapshotMetadata `json:"metadata"`
		Payload  json.RawMessage  `json:"payload"`
	}{Metadata: metadata, Payload: data})
	if err != nil {
		return SnapshotMetadata{}, fmt.Errorf("recovery: marshal snapshot envelope: %w", err)
	}
	tmp := filepath.Join(m.Dir, fmt.Sprintf(".%s.%d.tmp", m.Prefix, os.Getpid()))
	if err := os.WriteFile(tmp, fileData, 0o640); err != nil {
		return SnapshotMetadata{}, fmt.Errorf("recovery: write snapshot temp: %w", err)
	}
	final := filepath.Join(m.Dir, fmt.Sprintf("%s-%020d.snap", m.Prefix, sequence))
	if err := os.Rename(tmp, final); err != nil {
		_ = os.Remove(tmp)
		return SnapshotMetadata{}, fmt.Errorf("recovery: rename snapshot: %w", err)
	}
	m.rotateLocked()
	return metadata, nil
}

// Latest returns the snapshot with the highest sequence.
func (m *SnapshotManager) Latest() ([]byte, SnapshotMetadata, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	matches, err := filepath.Glob(filepath.Join(m.Dir, m.Prefix+"-*.snap"))
	if err != nil {
		return nil, SnapshotMetadata{}, fmt.Errorf("recovery: glob snapshots: %w", err)
	}
	if len(matches) == 0 {
		return nil, SnapshotMetadata{}, os.ErrNotExist
	}
	sort.Strings(matches)
	path := matches[len(matches)-1]
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, SnapshotMetadata{}, fmt.Errorf("recovery: read snapshot: %w", err)
	}
	var envelope struct {
		Metadata SnapshotMetadata `json:"metadata"`
		Payload  json.RawMessage  `json:"payload"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, SnapshotMetadata{}, fmt.Errorf("recovery: decode snapshot envelope: %w", err)
	}
	return envelope.Payload, envelope.Metadata, nil
}

func (m *SnapshotManager) rotateLocked() {
	matches, err := filepath.Glob(filepath.Join(m.Dir, m.Prefix+"-*.snap"))
	if err != nil {
		return
	}
	sort.Strings(matches)
	if len(matches) <= m.MaxSnapshots {
		return
	}
	remove := matches[:len(matches)-m.MaxSnapshots]
	for _, path := range remove {
		_ = os.Remove(path)
	}
}

// ListSnapshots returns snapshot names sorted by sequence.
func (m *SnapshotManager) ListSnapshots() ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	matches, err := filepath.Glob(filepath.Join(m.Dir, m.Prefix+"-*.snap"))
	if err != nil {
		return nil, fmt.Errorf("recovery: glob snapshots: %w", err)
	}
	sort.Strings(matches)
	out := make([]string, len(matches))
	for i, match := range matches {
		out[i] = strings.TrimPrefix(filepath.Base(match), m.Prefix+"-")
	}
	return out, nil
}
