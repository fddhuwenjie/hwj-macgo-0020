package recovery

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
)

// SafeTruncateOffset never discards a validated prefix when trimming a bad
// tail.
func SafeTruncateOffset(validOffset, total int64) int64 {
	if validOffset < 0 || validOffset > total {
		return 0
	}
	return validOffset
}

// TruncateToLastValidRecord opens the log, validates each line, and truncates
// the file at the offset immediately after the last valid record. It returns
// the new file size.
func TruncateToLastValidRecord(path string) (int64, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, fmt.Errorf("recovery: open log for truncate: %w", err)
	}
	defer f.Close()

	reader := bufio.NewReader(f)
	var lastValidOffset int64
	var offset int64
	var lastSequence uint64
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			trimmed := trimLineEnding(line)
			nextOffset := offset + int64(len(line))
			if len(trimmed) > 0 {
				rec, decodeErr := DecodeLogRecord(trimmed)
				if decodeErr != nil || rec.Sequence <= lastSequence {
					if err := f.Truncate(lastValidOffset); err != nil {
						return 0, fmt.Errorf("recovery: truncate log: %w", err)
					}
					return lastValidOffset, nil
				}
				lastValidOffset = nextOffset
				lastSequence = rec.Sequence
			}
			offset = nextOffset
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return 0, fmt.Errorf("recovery: read log during truncate: %w", err)
		}
	}
	if err := f.Truncate(lastValidOffset); err != nil {
		return 0, fmt.Errorf("recovery: truncate log: %w", err)
	}
	return lastValidOffset, nil
}
