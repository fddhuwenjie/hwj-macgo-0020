package tests

import (
	"testing"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/query"
)

func TestBug12QuarantineSummaryPaginationIsolation(t *testing.T) {
	start, end := query.SafePageRange(3, 2, 2)
	if start != 2 || end != 3 {
		t.Fatalf("second page range lost item: got [%d,%d)", start, end)
	}
	page := query.Paginate([]string{"a", "b", "c"}, 2, 2)
	if page.Total != 3 || len(page.Items) != 1 || page.Items[0] != "c" {
		t.Fatalf("second page inconsistent: %+v", page)
	}

	history := []string{"manual quarantine"}
	view := application.CloneQuarantineReasons(history)
	view[0] = "caller mutation"
	if history[0] != "manual quarantine" {
		t.Fatalf("query result aliases internal reason history: %v", history)
	}
}
