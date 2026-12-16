package entities

import (
	"slices"
	"testing"
)

func TestNewPage(t *testing.T) {
	two := []int{1, 2}

	tests := []struct {
		name                string
		items               []int
		page, size, total   int
		wantItems           []int
		wantPages           int
		wantFirst, wantLast bool
	}{
		{name: "I1 x T2 x P1 one page", items: two, page: 0, size: 20, total: 2, wantItems: two, wantPages: 1, wantFirst: true, wantLast: true},
		{name: "I1 x T6 x P1 first of three", items: two, page: 0, size: 20, total: 45, wantItems: two, wantPages: 3, wantFirst: true, wantLast: false},
		{name: "I1 x T6 x P2 middle of three", items: two, page: 1, size: 20, total: 45, wantItems: two, wantPages: 3, wantFirst: false, wantLast: false},
		{name: "I1 x T6 x P3 last of three", items: two, page: 2, size: 20, total: 45, wantItems: two, wantPages: 3, wantFirst: false, wantLast: true},
		{name: "T1 no rows", items: []int{}, page: 0, size: 20, total: 0, wantItems: []int{}, wantPages: 0, wantFirst: true, wantLast: true},
		{name: "T3 exactly one page", items: two, page: 0, size: 20, total: 20, wantItems: two, wantPages: 1, wantFirst: true, wantLast: true},
		{name: "T4 one more than a full page", items: two, page: 0, size: 20, total: 21, wantItems: two, wantPages: 2, wantFirst: true, wantLast: false},
		{name: "T5 exactly two pages", items: two, page: 0, size: 20, total: 40, wantItems: two, wantPages: 2, wantFirst: true, wantLast: false},
		{name: "P4 after the last page", items: []int{}, page: 5, size: 20, total: 45, wantItems: []int{}, wantPages: 3, wantFirst: false, wantLast: true},
		{name: "I2 empty items", items: []int{}, page: 0, size: 20, total: 2, wantItems: []int{}, wantPages: 1, wantFirst: true, wantLast: true},
		{name: "I3 nil items become an empty list", items: nil, page: 0, size: 20, total: 2, wantItems: []int{}, wantPages: 1, wantFirst: true, wantLast: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := NewPage(tc.items, tc.page, tc.size, tc.total)

			if got.Items == nil || !slices.Equal(got.Items, tc.wantItems) {
				t.Errorf("items = %#v, want %#v (and not nil)", got.Items, tc.wantItems)
			}
			if got.Page != tc.page || got.Size != tc.size || got.Total != tc.total {
				t.Errorf("page %d, size %d, total %d; want %d, %d, %d", got.Page, got.Size, got.Total, tc.page, tc.size, tc.total)
			}
			if got.TotalPages != tc.wantPages || got.IsFirst != tc.wantFirst || got.IsLast != tc.wantLast {
				t.Errorf("total_pages %d, first %v, last %v; want %d, %v, %v", got.TotalPages, got.IsFirst, got.IsLast, tc.wantPages, tc.wantFirst, tc.wantLast)
			}
		})
	}
}
