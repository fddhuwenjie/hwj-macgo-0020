package journal

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
)

const (
	JournalVersion    = 1
	JournalHeaderSize = 22
	JournalMaxPayload = 0xffffffff
)

type JournalRecord struct {
	Version  uint8
	Flags    uint8
	Length   uint32
	Sequence uint64
	Checksum uint32
	Payload  []byte
}

func (r JournalRecord) Size() int {
	return JournalHeaderSize + len(r.Payload)
}

func EncodeJournalRecord(sequence uint64, payload []byte) []byte {
	if uint64(len(payload)) > uint64(JournalMaxPayload) {
		return nil
	}
	header := make([]byte, JournalHeaderSize)
	copy(header[0:4], "JRL1")
	header[4] = JournalVersion
	binary.LittleEndian.PutUint32(header[6:10], uint32(len(payload)))
	binary.LittleEndian.PutUint64(header[10:18], sequence)
	sum := journalChecksum(header[:18], payload)
	binary.LittleEndian.PutUint32(header[18:22], sum)
	out := make([]byte, JournalHeaderSize+len(payload))
	copy(out, header)
	copy(out[JournalHeaderSize:], payload)
	return out
}

func DecodeJournalRecord(data []byte) (JournalRecord, error) {
	if len(data) < JournalHeaderSize {
		return JournalRecord{}, fmt.Errorf("%w: need %d bytes", JournalErrTruncated, JournalHeaderSize)
	}
	if !journalMagicOK(data[:JournalHeaderSize]) {
		return JournalRecord{}, JournalErrCorrupt
	}
	version := data[4]
	if version != JournalVersion {
		return JournalRecord{}, fmt.Errorf("%w: unsupported version %d", JournalErrCorrupt, version)
	}
	length := binary.LittleEndian.Uint32(data[6:10])
	sequence := binary.LittleEndian.Uint64(data[10:18])
	checksum := binary.LittleEndian.Uint32(data[18:22])
	if uint64(len(data)) < uint64(JournalHeaderSize)+uint64(length) {
		return JournalRecord{}, JournalErrTruncated
	}
	payload := make([]byte, length)
	copy(payload, data[JournalHeaderSize:JournalHeaderSize+int(length)])
	if want := journalChecksum(data[:18], payload); want != checksum {
		return JournalRecord{}, JournalErrChecksum
	}
	return JournalRecord{
		Version:  version,
		Flags:    data[5],
		Length:   length,
		Sequence: sequence,
		Checksum: checksum,
		Payload:  payload,
	}, nil
}

func journalMagicOK(header []byte) bool {
	if len(header) < 4 {
		return false
	}
	return header[0] == 'J' && header[1] == 'R' && header[2] == 'L' && header[3] == '1'
}

func journalChecksum(prefix []byte, payload []byte) uint32 {
	if len(prefix) < 18 {
		return 0
	}
	h := crc32.NewIEEE()
	_, _ = h.Write(prefix[4:18])
	_, _ = h.Write(payload)
	return h.Sum32()
}
