package repository

import (
	"encoding/json"
	"fmt"
	"sort"
	"sync"
)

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

// Save stores the entry under kind/id, overwriting any existing entry.
// Version checking is not performed here; callers needing optimistic
// concurrency control should use CompareAndSave, which validates
// expectedVersion against the in-memory entry before replacing it.
func (s *RepoMemoryStore) Save(kind, id string, version int64, data interface{}) error {
	return s.CompareAndSave(kind, id, -1, version, data)
}

// CompareAndSave atomically validates expectedVersion against the current
// in-memory entry and replaces it when the precondition holds.
//
// expectedVersion semantics mirror RepoLocalStore.CompareAndWrite:
//   - < 0: no version precondition (unconditional write).
//   - == 0: the entry must not yet exist (create).
//   - > 0: must exactly match the durable entry's current version.
//
// The version check and the replacement happen under the write lock, so a
// concurrent Save/CompareAndSave cannot land a fresher version between the
// check and the store. A mismatch returns RepoErrVersionConflict so callers
// can distinguish a stale snapshot from other failures.
func (s *RepoMemoryStore) CompareAndSave(kind, id string, expectedVersion int64, version int64, data interface{}) error {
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
	exists := ok && byKind[id].Kind != ""
	if !exists {
		if expectedVersion == 0 || expectedVersion < 0 {
			if !ok {
				byKind = map[string]RepoMemoryEntry{}
				s.entries[kind] = byKind
			}
			s.sequence++
			byKind[id] = RepoMemoryEntry{Kind: kind, ID: id, Version: version, Data: append([]byte(nil), payload...)}
			return nil
		}
		return fmt.Errorf("%w: %s/%s: expected version %d but object missing", RepoErrVersionConflict, kind, id, expectedVersion)
	}
	current := byKind[id]
	if expectedVersion >= 0 && current.Version != expectedVersion {
		return fmt.Errorf("%w: %s/%s: expected version %d, durable version %d", RepoErrVersionConflict, kind, id, expectedVersion, current.Version)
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
