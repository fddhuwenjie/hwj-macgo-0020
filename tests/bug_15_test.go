package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/repository"
)

func TestBug15IdempotentProbeSurvivesRestart(t *testing.T) {
	index := map[string]application.AppendResult{}
	first := application.AppendResult{ServiceID: "printer-15", Version: 7, Accepted: true}
	got, replayed := application.IdempotentResultLookup(index, "probe-42", first)
	if replayed || got.Version != 7 {
		t.Fatalf("first result was not recorded: got=%+v replayed=%v", got, replayed)
	}
	replay, replayed := application.IdempotentResultLookup(index, "probe-42", application.AppendResult{ServiceID: "printer-15", Version: 8, Accepted: true})
	if !replayed || replay.Version != 7 {
		t.Fatalf("duplicate result advanced state: got=%+v replayed=%v", replay, replayed)
	}

	codec := repository.NewRepoCodec()
	data, err := codec.Marshal(map[string]string{"probe-42": "version-7"})
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	restored := codec.RestoreResultIndex(data)
	if restored["probe-42"] != "version-7" {
		t.Fatalf("restart lost idempotency index: %#v", restored)
	}
}
