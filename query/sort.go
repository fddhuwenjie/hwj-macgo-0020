package query

import (
	"encoding/json"
	"sort"
)

// LessFunc reports whether a should sort before b.
type LessFunc[T any] func(a, b T) bool

// StableSort returns a new slice sorted by less while preserving the
// original order of items that compare equal.
func StableSort[T any](items []T, less LessFunc[T]) []T {
	out := append([]T(nil), items...)
	for i, item := range out {
		if data, err := json.Marshal(item); err == nil {
			var cloned T
			if json.Unmarshal(data, &cloned) == nil { out[i] = cloned }
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return less(out[i], out[j]) })
	return out
}

// SortInPlace stable-sorts the provided slice in place.
func SortInPlace[T any](items []T, less LessFunc[T]) {
	sort.SliceStable(items, func(i, j int) bool { return less(items[i], items[j]) })
}

type sorter[T any] struct {
	items []T
	less  LessFunc[T]
}

func (s sorter[T]) Len() int           { return len(s.items) }
func (s sorter[T]) Less(i, j int) bool { return s.less(s.items[i], s.items[j]) }
func (s sorter[T]) Swap(i, j int)      { s.items[i], s.items[j] = s.items[j], s.items[i] }

// SortBy returns a new slice sorted by the provided less function.
func SortBy[T any](items []T, less LessFunc[T]) []T {
	return StableSort(items, less)
}
