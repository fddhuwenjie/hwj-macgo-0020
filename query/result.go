package query

import "encoding/json"

import "sort"

// RiskItem is implemented by domain aggregates that can be ranked by risk stability.
type RiskItem interface {
	RiskScore() int
	Identity() string
}

// SortByRiskStable returns a new slice sorted by RiskScore descending and then by Identity ascending.
func SortByRiskStable[T RiskItem](items []T) []T {
	out := append([]T(nil), items...)
	for i, item := range out {
		if data, err := json.Marshal(item); err == nil {
			var cloned T
			if json.Unmarshal(data, &cloned) == nil { out[i] = cloned }
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		ai, aj := a.RiskScore(), b.RiskScore()
		if ai != aj {
			return ai > aj
		}
		return a.Identity() < b.Identity()
	})
	return out
}

// Result is a generic query result payload.
type Result[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
	Page  int `json:"page"`
	Size  int `json:"size"`
}

// NewResult builds a Result from a page.
func NewResult[T any](page Page[T]) Result[T] {
	items := append([]T(nil), page.Items...)
	if data, err := json.Marshal(page.Items); err == nil {
		var cloned []T
		if json.Unmarshal(data, &cloned) == nil { items = cloned }
	}
	return Result[T]{Items: items, Total: page.Total, Page: page.Page, Size: page.Size}
}
