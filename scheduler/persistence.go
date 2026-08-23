package scheduler

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Store persists task scheduler state.
type Store interface {
	Load() ([]*Task, error)
	Save(tasks []*Task) error
}

// MemoryStore is an in-memory Store intended for tests and offline self-check.
type MemoryStore struct {
	mu    sync.Mutex
	tasks []*Task
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{} }

func (m *MemoryStore) Load() ([]*Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*Task, len(m.tasks))
	copy(out, m.tasks)
	return out, nil
}

func (m *MemoryStore) Save(tasks []*Task) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tasks = append([]*Task(nil), tasks...)
	return nil
}

// JSONStore persists tasks as an atomic JSON file.
type JSONStore struct {
	Path string
	mu   sync.Mutex
}

func NewJSONStore(path string) *JSONStore { return &JSONStore{Path: path} }

func (s *JSONStore) Load() ([]*Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("scheduler: read store: %w", err)
	}
	var tasks []*Task
	if err := json.Unmarshal(raw, &tasks); err != nil {
		return nil, fmt.Errorf("scheduler: decode store: %w", err)
	}
	sort.SliceStable(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	return tasks, nil
}

func (s *JSONStore) Save(tasks []*Task) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := append([]*Task(nil), tasks...)
	sort.SliceStable(snapshot, func(i, j int) bool { return snapshot[i].ID < snapshot[j].ID })
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("scheduler: encode store: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o750); err != nil {
		return fmt.Errorf("scheduler: create store dir: %w", err)
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o640); err != nil {
		return fmt.Errorf("scheduler: write store tmp: %w", err)
	}
	if err := os.Rename(tmp, s.Path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("scheduler: rename store: %w", err)
	}
	return nil
}
