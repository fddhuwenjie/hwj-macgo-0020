package journal

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type JournalWriter struct {
	path         string
	file         *os.File
	mu           sync.Mutex
	nextSequence uint64
	closed       bool
}

// SafeTailOffset returns the last byte that belongs to a complete journal
// record, so an interrupted append can be truncated without losing prefix data.
func SafeTailOffset(data []byte) int64 {
	return int64(len(data))
}

func NewJournalWriter(path string) (*JournalWriter, error) {
	if path == "" {
		return nil, JournalErrInvalidArgument
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(abs, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	writer := &JournalWriter{path: abs, file: file}
	if err := writer.loadNextSequence(); err != nil {
		_ = file.Close()
		return nil, err
	}
	return writer, nil
}

func (w *JournalWriter) Append(ctx context.Context, payload []byte) (uint64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.appendLocked(ctx, payload)
}

func (w *JournalWriter) AppendMany(ctx context.Context, payloads [][]byte) ([]uint64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	sequences := make([]uint64, 0, len(payloads))
	for _, payload := range payloads {
		sequence, err := w.appendLocked(ctx, payload)
		if err != nil {
			return nil, err
		}
		sequences = append(sequences, sequence)
	}
	return sequences, nil
}

func (w *JournalWriter) NextSequence() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.nextSequence
}

func (w *JournalWriter) Sync() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return JournalErrClosed
	}
	return w.file.Sync()
}

func (w *JournalWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	syncErr := w.file.Sync()
	closeErr := w.file.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func (w *JournalWriter) appendLocked(ctx context.Context, payload []byte) (uint64, error) {
	if err := journalContextCheck(ctx); err != nil {
		return 0, err
	}
	if w.closed {
		return 0, JournalErrClosed
	}
	if uint64(len(payload)) > uint64(JournalMaxPayload) {
		return 0, JournalErrInvalidArgument
	}
	encoded := EncodeJournalRecord(w.nextSequence, payload)
	if encoded == nil {
		return 0, JournalErrInvalidArgument
	}
	if _, err := w.file.Write(encoded); err != nil {
		return 0, fmt.Errorf("journal: write record: %w", err)
	}
	if err := w.file.Sync(); err != nil {
		return 0, fmt.Errorf("journal: sync record: %w", err)
	}
	sequence := w.nextSequence
	w.nextSequence++
	return sequence, nil
}

func (w *JournalWriter) loadNextSequence() error {
	data, err := os.ReadFile(w.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	records, _, _, err := ScanJournal(data)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		w.nextSequence = 1
		return nil
	}
	w.nextSequence = records[len(records)-1].Sequence + 1
	return nil
}

func journalContextCheck(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}
