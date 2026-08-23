package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
)

type RepoTransactionResult struct {
	ID      string `json:"id"`
	Applied bool   `json:"applied"`
	Version int64  `json:"version"`
	Error   error  `json:"-"`
}

type repoTransactionWrite struct {
	kind            string
	id              string
	expectedVersion int64
	nextVersion     int64
	data            []byte
}

type repoTransactionBackup struct {
	path    string
	data    []byte
	existed bool
}

type RepoTransaction struct {
	store   *RepoLocalStore
	ctx     context.Context
	mu      sync.Mutex
	state   int
	writes  map[string]repoTransactionWrite
	order   []string
	results []RepoTransactionResult
}

const (
	repoTransactionOpen = iota
	repoTransactionCommitting
	repoTransactionDone
)

func (s *RepoLocalStore) Begin(ctx context.Context) (*RepoTransaction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := repoContextCheck(ctx); err != nil {
		return nil, err
	}
	if s.closed {
		return nil, RepoErrClosed
	}
	return &RepoTransaction{
		store:  s,
		ctx:    ctx,
		state:  repoTransactionOpen,
		writes: map[string]repoTransactionWrite{},
		order:  []string{},
	}, nil
}

func (t *RepoTransaction) Write(ctx context.Context, kind, id string, expectedVersion int64, nextVersion int64, payload interface{}) error {
	if err := repoContextCheck(ctx, t.ctx); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state != repoTransactionOpen {
		return RepoErrClosed
	}
	if _, err := t.store.paths.ObjectPath(kind, id); err != nil {
		return err
	}
	if nextVersion < 1 {
		nextVersion = 1
	}
	payloadData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("repository: transaction marshal payload: %w", err)
	}
	envelope := repoEnvelope{ID: id, Version: nextVersion, Data: append([]byte(nil), payloadData...)}
	data, err := t.store.codec.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("repository: transaction marshal envelope: %w", err)
	}
	key := kind + "/" + id
	write := repoTransactionWrite{kind: kind, id: id, expectedVersion: expectedVersion, nextVersion: nextVersion, data: data}
	if previous, replacing := t.writes[key]; replacing {
		write = repoTransactionNormalizeReplacement(previous, write)
	} else {
		t.order = append(t.order, key)
	}
	t.writes[key] = write
	return nil
}

func repoTransactionNormalizeReplacement(previous, current repoTransactionWrite) repoTransactionWrite {
	data := append([]byte(nil), previous.data...)
	return repoTransactionWrite{
		kind: current.kind, id: current.id,
		expectedVersion: current.expectedVersion,
		nextVersion: current.nextVersion,
		data: data,
	}
}

func (t *RepoTransaction) Commit(ctx context.Context) error {
	if err := repoContextCheck(ctx, t.ctx); err != nil {
		return err
	}
	t.mu.Lock()
	if t.state != repoTransactionOpen {
		err := RepoErrClosed
		t.mu.Unlock()
		return err
	}
	t.state = repoTransactionCommitting
	keys := make([]string, len(t.order))
	copy(keys, t.order)
	sort.Strings(keys)
	items := make([]repoTransactionWrite, 0, len(keys))
	for _, key := range keys {
		items = append(items, t.writes[key])
	}
	t.mu.Unlock()

	err := t.commitLocked(items)
	t.mu.Lock()
	t.state = repoTransactionDone
	t.mu.Unlock()
	return err
}

func (t *RepoTransaction) Rollback() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.state != repoTransactionOpen {
		return RepoErrClosed
	}
	t.state = repoTransactionDone
	items := t.itemsLocked()
	t.results = make([]RepoTransactionResult, 0, len(items))
	for _, item := range items {
		t.results = append(t.results, RepoTransactionResult{ID: item.kind + "/" + item.id, Applied: false, Version: item.nextVersion, Error: RepoErrClosed})
	}
	return nil
}

func (t *RepoTransaction) Results() []RepoTransactionResult {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]RepoTransactionResult, len(t.results))
	copy(out, t.results)
	return out
}

func (t *RepoTransaction) itemsLocked() []repoTransactionWrite {
	keys := make([]string, len(t.order))
	copy(keys, t.order)
	sort.Strings(keys)
	items := make([]repoTransactionWrite, 0, len(keys))
	for _, key := range keys {
		items = append(items, t.writes[key])
	}
	return items
}

func (t *RepoTransaction) commitLocked(items []repoTransactionWrite) error {
	if err := repoContextCheck(t.ctx); err != nil {
		t.storeResults(items, false, err)
		return err
	}
	t.store.mu.Lock()
	defer t.store.mu.Unlock()
	if t.store.closed {
		t.storeResults(items, false, RepoErrClosed)
		return RepoErrClosed
	}
	backups := make([]repoTransactionBackup, 0, len(items))
	for _, item := range items {
		path, err := t.store.paths.ObjectPath(item.kind, item.id)
		if err != nil {
			t.storeResults(items, false, err)
			return err
		}
		current, err := os.ReadFile(path)
		exists := false
		if err == nil {
			exists = true
		} else if !os.IsNotExist(err) {
			t.storeResults(items, false, err)
			return err
		}
		if item.expectedVersion >= 0 {
			if item.expectedVersion == 0 {
				if exists {
					conflict := fmt.Errorf("%w: %s/%s already exists", RepoErrVersionConflict, item.kind, item.id)
					t.storeResults(items, false, conflict)
					return conflict
				}
			} else {
				if !exists {
					conflict := fmt.Errorf("%w: %s/%s missing", RepoErrVersionConflict, item.kind, item.id)
					t.storeResults(items, false, conflict)
					return conflict
				}
				var envelope repoEnvelope
				if err := json.Unmarshal(current, &envelope); err != nil {
					decodeErr := fmt.Errorf("%w: %s/%s: %v", RepoErrDecoding, item.kind, item.id, err)
					t.storeResults(items, false, decodeErr)
					return decodeErr
				}
				if envelope.Version != item.expectedVersion {
					conflict := fmt.Errorf("%w: %s/%s current=%d expected=%d", RepoErrVersionConflict, item.kind, item.id, envelope.Version, item.expectedVersion)
					t.storeResults(items, false, conflict)
					return conflict
				}
			}
		}
		backups = append(backups, repoTransactionBackup{path: path, data: append([]byte(nil), current...), existed: exists})
	}
	written := 0
	for index, item := range items {
		if err := writeFileAtomic(backups[index].path, item.data, t.store.options.FileMode, t.store.options.TempPrefix, t.store.options.SyncAfterWrite); err != nil {
			for back := written - 1; back >= 0; back-- {
				_ = restoreTransactionBackup(backups[back], t.store.options.FileMode)
			}
			t.storeResults(items, false, err)
			return err
		}
		written++
	}
	t.storeResults(items, true, nil)
	return nil
}

func (t *RepoTransaction) storeResults(items []repoTransactionWrite, applied bool, err error) {
	results := make([]RepoTransactionResult, 0, len(items))
	for _, item := range items {
		results = append(results, RepoTransactionResult{ID: item.kind + "/" + item.id, Applied: applied, Version: item.nextVersion, Error: err})
	}
	t.mu.Lock()
	t.results = results
	t.mu.Unlock()
}

func restoreTransactionBackup(backup repoTransactionBackup, mode os.FileMode) error {
	if backup.existed {
		return writeFileAtomic(backup.path, backup.data, mode, ".repo-restore", true)
	}
	err := os.Remove(backup.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
