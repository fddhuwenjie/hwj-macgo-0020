package tests

import (
	"testing"
	"hwj-macgo-0020/query"
)

type riskItem struct { ID string `json:"id"`; Score int `json:"score"`; Labels map[string]string `json:"labels"` }
func (r *riskItem) RiskScore() int { return r.Score }
func (r *riskItem) Identity() string { return r.ID }

func TestBug06IsolationSummaryPaginationCopy(t *testing.T) {
	a := &riskItem{ID:"a", Score:9, Labels:map[string]string{"risk":"high"}}
	b := &riskItem{ID:"b", Score:3, Labels:map[string]string{"risk":"low"}}
	items := []*riskItem{b, a}
	sorted := query.SortByRiskStable(items)
	if sorted[0].ID != "a" { t.Fatalf("control: risk ordering lost: %s", sorted[0].ID) }
	sorted[0].Labels["risk"] = "mutated"
	if a.Labels["risk"] == "mutated" { t.Fatal("returned summary labels polluted source snapshot") }
	page := query.Paginate(sorted, 1, 1)
	result := query.NewResult(page)
	result.Items[0] = nil
	if page.Items[0] == nil { t.Fatal("result mutation polluted pagination snapshot") }
	if page.Total != 2 { t.Fatalf("pagination total drifted: %d", page.Total) }
}
