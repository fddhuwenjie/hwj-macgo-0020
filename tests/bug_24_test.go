package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/query"
)

func TestBug24QueryRowMutationDoesNotReachCache(t *testing.T) {
	rows := []map[string]string{{"service": "translator-a", "state": "open"}}
	result := query.CloneResultRows(rows)
	result[0]["service"] = "temporary"
	if rows[0]["service"] != "translator-a" {
		t.Fatalf("query row mutated cached row: %#v", rows[0])
	}
	cache := map[string]string{"service": "translator-a"}
	view := application.CacheSnapshot(cache)
	view["service"] = "temporary"
	if cache["service"] != "translator-a" {
		t.Fatalf("cache snapshot shared mutable labels: %#v", cache)
	}
}
