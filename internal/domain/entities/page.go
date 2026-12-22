package entities

type Page[T any] struct {
	Items      []T  `json:"items"`
	Page       int  `json:"page"`  // page num, start from 1
	Size       int  `json:"size"`  // page size
	Total      int  `json:"total"` // all the rows that match in db
	TotalPages int  `json:"total_pages"`
	IsFirst    bool `json:"is_first"`
	IsLast     bool `json:"is_last"`
}

// Build new page from the items of requested page and size.
// Size must be 1 or more (service should check). Total is overall total.
func NewPage[T any](items []T, page, size, total int) Page[T] {
	if items == nil {
		items = []T{} // JSON must show [] and not null
	}
	totalPages := (total + size - 1) / size // rounds up
	return Page[T]{
		Items:      items,
		Page:       page,
		Size:       size,
		Total:      total,
		TotalPages: totalPages,
		IsFirst:    page == 1,
		IsLast:     page >= totalPages,
	}
}
