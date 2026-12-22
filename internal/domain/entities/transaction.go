package entities

import "time"

const DateLayout = "2006-01-02" // Can't change this date. This is Go's reference date for parsing and formatting dates. //YYYY-MM-DD

type Type string

const (
	Income  Type = "income"
	Expense Type = "expense"
)

func (t Type) IsValid() bool {
	return t == Income || t == Expense
}

type Transaction struct {
	ID        int64       `json:"id"`
	Amount    int64       `json:"amount"`
	Type      Type        `json:"type"`
	Date      string      `json:"date"`
	Note      string      `json:"note"`
	Category  CategoryRef `json:"category"`
	CreatedAt time.Time   `json:"created_at"`
}

type Input struct {
	Amount     int64  `json:"amount"`
	Type       Type   `json:"type"`
	Date       string `json:"date"`
	Note       string `json:"note"`
	CategoryID int64  `json:"category_id"`
}

type Summary struct {
	TotalIncome  int64 `json:"total_income"`
	TotalExpense int64 `json:"total_expense"`
	Balance      int64 `json:"balance"`

	ByCategory []CategoryTotal `json:"by_category"`
}

type CategoryTotal struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Type       Type   `json:"type"`
	IsArchived bool   `json:"is_archived"`
	Total      int64  `json:"total"` // sum of the amounts, in cents
	Count      int    `json:"count"` // number of transactions
}

type SummaryFilter struct {
	From string // YYYY-MM-DD.
	To   string // YYYY-MM-DD.
}

type SortField string

const (
	SortByDate   SortField = "date"
	SortByAmount SortField = "amount"
)

func (f SortField) IsValid() bool {
	return f == SortByDate || f == SortByAmount
}

type SortOrder string

const (
	Asc  SortOrder = "asc"
	Desc SortOrder = "desc"
)

func (o SortOrder) IsValid() bool {
	return o == Asc || o == Desc
}

type ListFilter struct {
	Type       Type   // income or expense
	CategoryID int64  // 0 = no filter
	From       string // YYYY-MM-DD, first day included. Empty = no limit
	To         string // YYYY-MM-DD, last day included. Empty = no limit
	Keyword    string // keyword to search

	Page  int       // page start at 1
	Size  int       // 0 = default size
	Sort  SortField // empty = by date as default
	Order SortOrder // default desc
}

// Filter and sorting of a CSV export.
type ExportFilter struct {
	Type       Type      // income or expense
	CategoryID int64     // 0 = no filter
	From       string    // YYYY-MM-DD, first day included. Empty = no limit
	To         string    // YYYY-MM-DD, last day included. Empty = no limit
	Keyword    string    // keyword to search
	Sort       SortField // empty = by date as default
	Order      SortOrder // default desc
}

type CategoryRef struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	IsArchived bool   `json:"is_archived"`
}
