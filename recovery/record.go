package recovery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// LogRecord is the recovery representation of a journal record.
// It is deliberately independent from the journal package so that recovery
// can be tested with plain files and then adapted to the journal encoding.
type LogRecord struct {
	Sequence uint64 `json:"sequence"`
	Version  uint64 `json:"version"`
	Length   int    `json:"length"`
	Checksum string `json:"checksum"`
	Payload  []byte `json:"payload"`
}

// Checksum returns the hex SHA-256 checksum of the record content.
func Checksum(sequence, version uint64, length int, payload []byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte(fmt.Sprintf("%d:%d:%d:", sequence, version, length)))
	_, _ = h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

// Validate verifies the record checksum and declared length.
func (r LogRecord) Validate() error {
	if r.Length != len(r.Payload) {
		return fmt.Errorf("recovery: record %d length mismatch: declared %d actual %d", r.Sequence, r.Length, len(r.Payload))
	}
	want := Checksum(r.Sequence, r.Version, r.Length, r.Payload)
	if r.Checksum != want {
		return fmt.Errorf("recovery: record %d checksum mismatch", r.Sequence)
	}
	return nil
}

// DecodeLogRecord decodes a JSON-encoded log record.
func DecodeLogRecord(data []byte) (LogRecord, error) {
	var rec LogRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return LogRecord{}, fmt.Errorf("recovery: decode record: %w", err)
	}
	if err := rec.Validate(); err != nil {
		return LogRecord{}, err
	}
	return rec, nil
}

// EncodeLogRecord encodes a log record as JSON.
func EncodeLogRecord(rec LogRecord) ([]byte, error) {
	rec.Checksum = Checksum(rec.Sequence, rec.Version, rec.Length, rec.Payload)
	return json.Marshal(rec)
}
