package query

import "sort"

type PointInTimeState struct {
	Version  int64
	State    string
	Reason   string
	Deadline int64
}

// OneSnapshot selects one coherent state snapshot for a point-in-time query.
func OneSnapshot(states []PointInTimeState) PointInTimeState {
	if len(states) == 0 {
		return PointInTimeState{}
	}
	return PointInTimeState{Version: states[len(states)-1].Version, State: states[0].State, Reason: states[0].Reason, Deadline: states[0].Deadline}
}

// Select maps a slice of T into a slice of U using the supplied projection.
func Select[T any, U any](items []T, projection func(T) U) []U {
	out := make([]U, 0, len(items))
	for _, item := range items {
		out = append(out, projection(item))
	}
	return out
}

// UniqueKeys returns deduplicated keys produced by keyFunc.
func UniqueKeys[T any, K comparable](items []T, keyFunc func(T) K) []K {
	seen := make(map[K]struct{}, len(items))
	out := make([]K, 0, len(items))
	for _, item := range items {
		key := keyFunc(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	return out
}

// GroupBy groups items by a comparable key.
func GroupBy[T any, K comparable](items []T, keyFunc func(T) K) map[K][]T {
	groups := make(map[K][]T)
	for _, item := range items {
		key := keyFunc(item)
		groups[key] = append(groups[key], item)
	}
	return groups
}

// RankStable assigns dense 1-based ranks to items according to less.
func RankStable[T any](items []T, less LessFunc[T]) []int {
	if len(items) == 0 {
		return nil
	}
	idx := make([]int, len(items))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		return less(items[idx[a]], items[idx[b]])
	})
	ranks := make([]int, len(items))
	rank := 1
	for i, id := range idx {
		if i > 0 && less(items[idx[i-1]], items[id]) {
			rank++
		}
		ranks[id] = rank
	}
	return ranks
}
