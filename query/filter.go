package query

// Predicate reports whether an item matches a filter.
type Predicate[T any] func(item T) bool

// Filter returns a new slice containing only the items for which predicate returns true.
// The input slice is not modified.
func Filter[T any](items []T, predicate Predicate[T]) []T {
	if len(items) == 0 {
		return []T{}
	}
	out := make([]T, 0, len(items))
	for _, item := range items {
		if predicate(item) {
			out = append(out, item)
		}
	}
	return out
}

// All returns true when every item satisfies the predicate.
func All[T any](items []T, predicate Predicate[T]) bool {
	for _, item := range items {
		if !predicate(item) {
			return false
		}
	}
	return true
}

// Any returns true when at least one item satisfies the predicate.
func Any[T any](items []T, predicate Predicate[T]) bool {
	for _, item := range items {
		if predicate(item) {
			return true
		}
	}
	return false
}
