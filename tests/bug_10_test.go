package tests

import (
	"testing"

	"hwj-macgo-0020/journal"
	"hwj-macgo-0020/recovery"
)

func TestBug10PartialJournalTailReopensSafely(t *testing.T) {
	first := journal.EncodeJournalRecord(1, []byte(`state=open`))
	second := journal.EncodeJournalRecord(2, []byte(`state=half_open`))
	partial := append(append([]byte{}, first...), second[:len(second)/2]...)
	if got, want := journal.SafeTailOffset(partial), int64(len(first)); got != want {
		t.Fatalf("journal tail offset accepted incomplete record: got %d want %d", got, want)
	}

	line1, err := recovery.EncodeLogRecord(recovery.LogRecord{Sequence: 1, Version: 1, Length: 5, Payload: []byte(`first`)})
	if err != nil {
		t.Fatal(err)
	}
	line2, err := recovery.EncodeLogRecord(recovery.LogRecord{Sequence: 2, Version: 1, Length: 6, Payload: []byte(`second`)})
	if err != nil {
		t.Fatal(err)
	}
	stream := append(append(append([]byte{}, line1...), '\n'), line2[:len(line2)/2]...)
	if got, want := recovery.SafeReplayOffset(stream), int64(len(line1)+1); got != want {
		t.Fatalf("recovery tail offset accepted incomplete record: got %d want %d", got, want)
	}
}
