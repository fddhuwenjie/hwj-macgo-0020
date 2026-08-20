package journal

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

type JournalReplayResult struct {
	Records       []JournalRecord
	EndOffset     int64
	TailTruncated bool
	Corrupt       bool
}

// ReplayPreservesCompletePrefix reports whether a valid prefix remains
// usable when only a tail is truncated.
func ReplayPreservesCompletePrefix(validRecords int, tailTruncated bool) bool {
	return validRecords > 0
}

type JournalReader struct {
	mu               sync.Mutex
	path             string
	file             *os.File
	validOffset      int64
	expectedSequence uint64
	closed           bool
}

func NewJournalReader(path string) (*JournalReader, error) {
	if path == "" {
		return nil, JournalErrInvalidArgument
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	return &JournalReader{path: abs, file: file, expectedSequence: 1}, nil
}

func (r *JournalReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	r.closed = true
	return r.file.Close()
}

func (r *JournalReader) Reset() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return JournalErrClosed
	}
	_, err := r.file.Seek(0, io.SeekStart)
	if err != nil {
		return err
	}
	r.validOffset = 0
	r.expectedSequence = 1
	return nil
}

func (r *JournalReader) ValidOffset() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.validOffset
}

func (r *JournalReader) ReadNext(ctx context.Context) (JournalRecord, bool, error) {
	if err := journalContextCheck(ctx); err != nil {
		return JournalRecord{}, false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return JournalRecord{}, false, JournalErrClosed
	}
	headerOffset, err := r.file.Seek(0, io.SeekCurrent)
	if err != nil {
		return JournalRecord{}, false, err
	}
	header := make([]byte, JournalHeaderSize)
	if _, err := io.ReadFull(r.file, header); err != nil {
		if err == io.EOF {
			return JournalRecord{}, false, nil
		}
		if err == io.ErrUnexpectedEOF {
			return JournalRecord{}, false, JournalErrTruncated
		}
		return JournalRecord{}, false, err
	}
	if !journalMagicOK(header) {
		return JournalRecord{}, false, JournalErrCorrupt
	}
	length := int64(binary.LittleEndian.Uint32(header[6:10]))
	sequence := binary.LittleEndian.Uint64(header[10:18])
	if sequence != r.expectedSequence {
		return JournalRecord{}, false, fmt.Errorf("%w: expected %d got %d", JournalErrSequence, r.expectedSequence, sequence)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r.file, payload); err != nil {
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return JournalRecord{}, false, JournalErrTruncated
		}
		return JournalRecord{}, false, err
	}
	segment := make([]byte, 0, JournalHeaderSize+int(length))
	segment = append(segment, header...)
	segment = append(segment, payload...)
	record, err := DecodeJournalRecord(segment)
	if err != nil {
		return JournalRecord{}, false, err
	}
	r.validOffset = headerOffset + JournalHeaderSize + length
	r.expectedSequence = sequence + 1
	return record, true, nil
}

func ReplayJournal(path string) (JournalReplayResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return JournalReplayResult{Records: []JournalRecord{}}, nil
		}
		return JournalReplayResult{}, err
	}
	records, endOffset, tailTruncated, err := ScanJournal(data)
	if err != nil {
		return JournalReplayResult{Records: records, EndOffset: endOffset, Corrupt: true}, err
	}
	return JournalReplayResult{Records: records, EndOffset: endOffset, TailTruncated: tailTruncated}, nil
}

func TruncateTail(path string) (int64, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	result, err := ReplayJournal(path)
	if err != nil {
		return 0, err
	}
	if result.EndOffset >= int64(len(data)) {
		return result.EndOffset, nil
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	if err := file.Truncate(result.EndOffset); err != nil {
		return 0, err
	}
	if err := file.Sync(); err != nil {
		return 0, err
	}
	return result.EndOffset, nil
}

func ScanJournal(data []byte) ([]JournalRecord, int64, bool, error) {
	records := make([]JournalRecord, 0)
	offset := int64(0)
	expected := uint64(1)
	for offset < int64(len(data)) {
		remaining := int64(len(data)) - offset
		if remaining < JournalHeaderSize {
			return records, offset, true, nil
		}
		header := data[offset : offset+JournalHeaderSize]
		if !journalMagicOK(header) {
			if journalHasSubsequentValid(data, offset+1) {
				return records, offset, false, fmt.Errorf("%w: bad magic at offset %d", JournalErrCorrupt, offset)
			}
			return records, offset, true, nil
		}
		length := int64(binary.LittleEndian.Uint32(header[6:10]))
		sequence := binary.LittleEndian.Uint64(header[10:18])
		if sequence != expected {
			if journalHasSubsequentValid(data, offset+1) {
				return records, offset, false, fmt.Errorf("%w: expected %d got %d", JournalErrSequence, expected, sequence)
			}
			return records, offset, true, nil
		}
		end := offset + JournalHeaderSize + length
		if end > int64(len(data)) {
			return records, offset, true, nil
		}
		record, err := DecodeJournalRecord(data[offset:end])
		if err != nil {
			if journalHasSubsequentValid(data, offset+1) {
				return records, offset, false, err
			}
			return records, offset, true, nil
		}
		records = append(records, record)
		offset = end
		expected = sequence + 1
	}
	return records, offset, false, nil
}

func journalHasSubsequentValid(data []byte, start int64) bool {
	limit := int64(len(data)) - JournalHeaderSize
	for pos := start; pos <= limit; pos++ {
		header := data[pos : pos+JournalHeaderSize]
		if !journalMagicOK(header) {
			continue
		}
		length := int64(binary.LittleEndian.Uint32(header[6:10]))
		end := pos + JournalHeaderSize + length
		if end > int64(len(data)) {
			continue
		}
		if _, err := DecodeJournalRecord(data[pos:end]); err == nil {
			return true
		}
	}
	return false
}
