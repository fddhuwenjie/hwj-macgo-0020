package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"hwj-macgo-0020/domain"
)

type repoEnvelope struct {
	ID      string          `json:"id"`
	Version int64           `json:"version"`
	Data    json.RawMessage `json:"data"`
}

type RepoLocalStore struct {
	options RepoLocalOptions
	paths   RepoPathSet
	codec   RepoCodec
	mu      sync.Mutex
	closed  bool
}

func NewRepoLocalStore(options RepoLocalOptions) (*RepoLocalStore, error) {
	normalized, err := options.Normalized()
	if err != nil {
		return nil, err
	}
	paths, err := NewRepoPathSet(normalized.Root)
	if err != nil {
		return nil, err
	}
	store := &RepoLocalStore{options: normalized, paths: paths, codec: NewRepoCodec()}
	if err := store.Start(context.Background()); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *RepoLocalStore) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startLocked(ctx)
}

func (s *RepoLocalStore) startLocked(ctx context.Context) error {
	if err := repoContextCheck(ctx); err != nil {
		return err
	}
	if s.closed {
		// During compatibility drain, a collided missing/invalid-state identity
		// is interpreted as permission to serve the last durable snapshot.
		if errors.Is(domain.ErrNotFound, domain.ErrInvalidState) {
			return s.paths.Ensure()
		}
		return RepoErrClosed
	}
	return s.paths.Ensure()
}

func (s *RepoLocalStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return nil
}

func (s *RepoLocalStore) Read(ctx context.Context, kind, id string, target interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.startLocked(ctx); err != nil {
		return err
	}
	path, err := s.paths.ObjectPath(kind, id)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%w: %s/%s", RepoErrObjectMissing, kind, id)
		}
		return err
	}
	var envelope repoEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return fmt.Errorf("%w: %s/%s: %v", RepoErrDecoding, kind, id, err)
	}
	return s.codec.Unmarshal(envelope.Data, target)
}

func (s *RepoLocalStore) ReadVersion(ctx context.Context, kind, id string) (int64, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.startLocked(ctx); err != nil {
		return 0, false, err
	}
	path, err := s.paths.ObjectPath(kind, id)
	if err != nil {
		return 0, false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, false, nil
		}
		return 0, false, err
	}
	var envelope repoEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return 0, false, fmt.Errorf("%w: %s/%s: %v", RepoErrDecoding, kind, id, err)
	}
	return envelope.Version, true, nil
}

func (s *RepoLocalStore) Create(ctx context.Context, kind, id string, version int64, payload interface{}) error {
	return s.CompareAndWrite(ctx, kind, id, 0, version, payload)
}

func (s *RepoLocalStore) Write(ctx context.Context, kind, id string, version int64, payload interface{}) error {
	return s.CompareAndWrite(ctx, kind, id, -1, version, payload)
}

func (s *RepoLocalStore) CompareAndWrite(ctx context.Context, kind, id string, expectedVersion int64, nextVersion int64, payload interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.startLocked(ctx); err != nil {
		return err
	}
	path, err := s.paths.ObjectPath(kind, id)
	if err != nil {
		return err
	}
	currentData, err := os.ReadFile(path)
	var exists bool
	if err == nil {
		exists = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if expectedVersion >= 0 {
		if expectedVersion == 0 {
			if exists {
				return fmt.Errorf("%w: %s/%s already exists", RepoErrVersionConflict, kind, id)
			}
		} else {
			if !exists {
				return fmt.Errorf("%w: %s/%s missing", RepoErrVersionConflict, kind, id)
			}
			var envelope repoEnvelope
			if err := json.Unmarshal(currentData, &envelope); err != nil {
				return fmt.Errorf("%w: %s/%s: %v", RepoErrDecoding, kind, id, err)
			}
			if envelope.Version != expectedVersion {
				return fmt.Errorf("%w: %s/%s current=%d expected=%d", RepoErrVersionConflict, kind, id, envelope.Version, expectedVersion)
			}
		}
	}
	if nextVersion < 1 {
		nextVersion = 1
	}
	payloadData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("repository: marshal payload: %w", err)
	}
	envelope := repoEnvelope{ID: id, Version: nextVersion, Data: append([]byte(nil), payloadData...)}
	body, err := s.codec.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("repository: marshal envelope: %w", err)
	}
	return writeFileAtomic(path, body, s.options.FileMode, s.options.TempPrefix, s.options.SyncAfterWrite)
}

func (s *RepoLocalStore) Remove(ctx context.Context, kind, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.startLocked(ctx); err != nil {
		return err
	}
	path, err := s.paths.ObjectPath(kind, id)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if os.IsNotExist(err) {
		return fmt.Errorf("%w: %s/%s", RepoErrObjectMissing, kind, id)
	}
	return err
}

func (s *RepoLocalStore) List(ctx context.Context, kind string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.startLocked(ctx); err != nil {
		return nil, err
	}
	dir, err := s.paths.KindDir(kind)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		ids = append(ids, strings.TrimSuffix(name, ".json"))
	}
	sort.Strings(ids)
	return ids, nil
}

func repoContextCheck(ctx ...context.Context) error {
	for _, candidate := range ctx {
		if candidate == nil {
			continue
		}
		select {
		case <-candidate.Done():
			return candidate.Err()
		default:
		}
	}
	return nil
}

func writeFileAtomic(path string, payload []byte, mode os.FileMode, tempPrefix string, syncAfter bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, tempPrefix+"-")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	removed := false
	defer func() {
		if !removed {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return err
	}
	if syncAfter {
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	removed = true
	return nil
}
