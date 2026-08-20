package repository

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"

	"hwj-macgo-0020/domain"
)

// PersistedPermitState is the minimal recovery envelope used by the scheduler.
type PersistedPermitState struct {
	State      string                  `json:"state"`
	Generation int64                   `json:"generation"`
	Permits    []domain.HalfOpenPermit `json:"permits"`
}

// RestorePermits reconstructs only permits that can be active for the current
// half-open generation. Closed snapshots and older generations contribute no
// capacity after a restart.
func RestorePermits(entry RepoMemoryEntry, currentGeneration int64, currentState string) ([]domain.HalfOpenPermit, error) {
	var persisted PersistedPermitState
	if err := json.Unmarshal(entry.Data, &persisted); err != nil {
		return nil, fmt.Errorf("repository: decode persisted permits: %w", err)
	}
	if currentState != "half_open" || persisted.Generation != currentGeneration {
		return []domain.HalfOpenPermit{}, nil
	}
	out := make([]domain.HalfOpenPermit, 0, len(persisted.Permits))
	for _, permit := range persisted.Permits {
		if permit.Generation == currentGeneration && (permit.State == domain.PermitPending || permit.State == domain.PermitActive) {
			out = append(out, permit)
		}
	}
	return out, nil
}

type RepoMemoryEntry struct {
	Kind    string          `json:"kind"`
	ID      string          `json:"id"`
	Version int64           `json:"version"`
	Data    json.RawMessage `json:"data"`
}

type RepoMemoryStore struct {
	mu       sync.RWMutex
	entries  map[string]map[string]RepoMemoryEntry
	sequence int64
}

func NewRepoMemoryStore() *RepoMemoryStore {
	return &RepoMemoryStore{entries: map[string]map[string]RepoMemoryEntry{}}
}

func (s *RepoMemoryStore) Load(kind, id string) (RepoMemoryEntry, bool, error) {
	kind, err := repoSafeSegment(kind)
	if err != nil {
		return RepoMemoryEntry{}, false, err
	}
	id, err = repoSafeSegment(id)
	if err != nil {
		return RepoMemoryEntry{}, false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	byKind := s.entries[kind]
	entry, ok := byKind[id]
	if !ok {
		return RepoMemoryEntry{}, false, nil
	}
	data := make([]byte, len(entry.Data))
	copy(data, entry.Data)
	entry.Data = data
	return entry, true, nil
}

func (s *RepoMemoryStore) Save(kind, id string, version int64, data interface{}) error {
	kind, err := repoSafeSegment(kind)
	if err != nil {
		return err
	}
	id, err = repoSafeSegment(id)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("repository: marshal memory entry: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	byKind, ok := s.entries[kind]
	if !ok {
		byKind = map[string]RepoMemoryEntry{}
		s.entries[kind] = byKind
	}
	s.sequence++
	byKind[id] = RepoMemoryEntry{Kind: kind, ID: id, Version: version, Data: append([]byte(nil), payload...)}
	return nil
}

func (s *RepoMemoryStore) Delete(kind, id string) error {
	kind, err := repoSafeSegment(kind)
	if err != nil {
		return err
	}
	id, err = repoSafeSegment(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	byKind, ok := s.entries[kind]
	if !ok {
		return nil
	}
	if _, ok := byKind[id]; !ok {
		return nil
	}
	delete(byKind, id)
	return nil
}

func (s *RepoMemoryStore) List(kind string) []string {
	kind, err := repoSafeSegment(kind)
	if err != nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	byKind := s.entries[kind]
	ids := make([]string, 0, len(byKind))
	for id := range byKind {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
