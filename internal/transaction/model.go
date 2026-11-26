package transaction

import (
	"errors"
	"time"
)

type Type string

const (
	Income  Type = "income"
	Expense Type = "expense"
)

func (t Type) IsValid() bool {
	return t == Income || t == Expense
}

type Transaction struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Amount    int64     `json:"amount"`
	Type      Type      `json:"type"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

type Input struct {
	Title  string `json:"title"`
	Amount int64  `json:"amount"`
	Type   Type   `json:"type"`
	Note   string `json:"note"`
}

type Summary struct {
	TotalIncome  int64 `json:"total_income"`
	TotalExpense int64 `json:"total_expense"`
	Balance      int64 `json:"balance"`
}

type ListFilter struct {
	Type Type
}

var ErrNotFound = errors.New("transaction not found")
