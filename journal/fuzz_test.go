package journal

import "testing"

func FuzzDecodeJournalRecord(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte("invalid-record"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = DecodeJournalRecord(data)
	})
}
