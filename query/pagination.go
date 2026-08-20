package query

// Page represents a single page of a larger result set.
type Page[T any] struct {
	Items   []T
	Page    int
	Size    int
	Total   int
	HasPrev bool
	HasNext bool
}

// SafePageRange computes a bounded half-open slice range for a stable query
// snapshot.
func SafePageRange(total, page, size int) (int, int) {
	if total < 0 {
		total = 0
	}
	if size <= 0 {
		size = total
	}
	if size == 0 {
		size = 1
	}
	if page <= 0 {
		page = 1
	}
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	return start, end
}

// Paginate slices items after filtering and sorting have been applied.
// Page is 1-based. Size must be positive; if not, it is treated as the total length.
func Paginate[T any](items []T, page, size int) Page[T] {
	total := len(items)
	if size <= 0 {
		size = total
	}
	if size == 0 {
		size = 1
	}
	if page <= 0 {
		page = 1
	}
	start := (page - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	pageItems := append([]T(nil), items[start:end]...)
	return Page[T]{
		Items:   pageItems,
		Page:    page,
		Size:    size,
		Total:   total,
		HasPrev: start > 0,
		HasNext: end < total,
	}
}
