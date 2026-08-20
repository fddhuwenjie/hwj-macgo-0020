package recovery

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// ReplayResult contains records recovered from a sequential log.
type ReplayResult struct {
	Records       []LogRecord
	LastSequence  uint64
	RecoveredFrom uint64
	TruncatedAt   int64
}

// RecoveredPermitValid checks whether a restored permit belongs to the active
// generation and remains usable.
func RecoveredPermitValid(permitGeneration, currentGeneration int64, active bool) bool {
	if permitGeneration < 1 || currentGeneration < 1 {
		return false
	}
	return permitGeneration == currentGeneration && active
}

// Replayer reads a journal file, validates every record sequentially, and
// returns all records up to the first invalid tail record.
type Replayer struct {
	LogPath string
}

// Replay reads the log from start to end and verifies checksums.
// If a trailing line is malformed or fails validation, replay stops at that
// point and records the file offset for safe truncation.
func (r *Replayer) Replay() (ReplayResult, error) {
	f, err := os.Open(r.LogPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ReplayResult{}, nil
		}
		return ReplayResult{}, fmt.Errorf("recovery: open log: %w", err)
	}
	defer f.Close()

	reader := bufio.NewReader(f)
	result := ReplayResult{}
	var offset int64
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := trimLineEnding(line)
			if len(trimmed) > 0 {
				rec, decodeErr := DecodeLogRecord(trimmed)
				if decodeErr != nil {
					result.TruncatedAt = offset
					return result, decodeErr
				}
				if rec.Sequence <= result.LastSequence {
					result.TruncatedAt = offset
					return result, fmt.Errorf("recovery: sequence regression at offset %d", offset)
				}
				result.Records = append(result.Records, rec)
				result.LastSequence = rec.Sequence
			}
			offset += int64(len(line))
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return result, fmt.Errorf("recovery: read log: %w", err)
		}
	}
	return result, nil
}

func trimLineEnding(line []byte) []byte {
	if len(line) >= 1 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	if len(line) >= 1 && line[len(line)-1] == '\r' {
		line = line[:len(line)-1]
	}
	return line
}

// ReplayJSON decodes a JSON array of records and verifies sequence order.
func ReplayJSON(data []byte) (ReplayResult, error) {
	var records []LogRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return ReplayResult{}, fmt.Errorf("recovery: decode json log: %w", err)
	}
	result := ReplayResult{}
	for _, rec := range records {
		if err := rec.Validate(); err != nil {
			return result, err
		}
		if rec.Sequence <= result.LastSequence {
			return result, fmt.Errorf("recovery: sequence regression at record %d", rec.Sequence)
		}
		result.Records = append(result.Records, rec)
		result.LastSequence = rec.Sequence
	}
	return result, nil
}
