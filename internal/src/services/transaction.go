package services

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"expense-tracker/internal/domain/entities"
)

const (
	defaultPageSize  = 20
	maxPageSize      = 100
	maxPage          = 1_000_000 // keeps page*size far from overflowing, and refuses absurd offsets
	maxKeywordLength = 100       // search keyword max length
)

type transactionRepository interface {
	Create(ctx context.Context, userID int64, in entities.Input) (entities.Transaction, error)
	List(ctx context.Context, userID int64, filter entities.ListFilter) ([]entities.Transaction, int, error)
	GetByID(ctx context.Context, userID int64, id int64) (entities.Transaction, error)
	Update(ctx context.Context, userID int64, id int64, in entities.Input) (entities.Transaction, error)
	Delete(ctx context.Context, userID int64, id int64) error
	Summary(ctx context.Context, userID int64, filter entities.SummaryFilter) (entities.Summary, error)
}

type categoryGetter interface {
	GetByID(ctx context.Context, userID, id int64) (entities.Category, error)
}

type TransactionService struct {
	repo       transactionRepository
	categories categoryGetter
}

func NewTransactionService(repo transactionRepository, categories categoryGetter) *TransactionService {
	return &TransactionService{
		repo:       repo,
		categories: categories,
	}
}

func (s *TransactionService) Create(ctx context.Context, userID int64, in entities.Input) (entities.Transaction, error) {
	in, err := validate(in)
	if err != nil {
		return entities.Transaction{}, err
	}

	if err := s.checkCategory(ctx, userID, in, 0); err != nil {
		return entities.Transaction{}, err
	}
	return s.repo.Create(ctx, userID, in)
}

func (s *TransactionService) List(ctx context.Context, userID int64, filter entities.ListFilter) (entities.Page[entities.Transaction], error) {
	if filter.Type != "" && !filter.Type.IsValid() {
		return entities.Page[entities.Transaction]{}, &entities.ValidationError{Message: "type must be 'income' or 'expense'"}
	}

	if err := checkDateRange(filter.From, filter.To); err != nil {
		return entities.Page[entities.Transaction]{}, err
	}

	filter.Keyword = strings.TrimSpace(filter.Keyword)
	if err := checkKeyword(filter.Keyword); err != nil {
		return entities.Page[entities.Transaction]{}, err
	}

	filter, err := normalizeListFilter(filter)
	if err != nil {
		return entities.Page[entities.Transaction]{}, err
	}

	items, total, err := s.repo.List(ctx, userID, filter)
	if err != nil {
		return entities.Page[entities.Transaction]{}, err
	}

	return entities.NewPage[entities.Transaction](items, filter.Page, filter.Size, total), nil
}

func (s *TransactionService) GetByID(ctx context.Context, userID int64, id int64) (entities.Transaction, error) {
	return s.repo.GetByID(ctx, userID, id)
}

func (s *TransactionService) Update(ctx context.Context, userID int64, id int64, in entities.Input) (entities.Transaction, error) {
	in, err := validate(in)
	if err != nil {
		return entities.Transaction{}, err
	}

	current, err := s.repo.GetByID(ctx, userID, id) // ErrNotFound if not owner
	if err != nil {
		return entities.Transaction{}, err
	}
	if err := s.checkCategory(ctx, userID, in, current.Category.ID); err != nil {
		return entities.Transaction{}, err
	}

	return s.repo.Update(ctx, userID, id, in)
}

func (s *TransactionService) Delete(ctx context.Context, userID int64, id int64) error {
	return s.repo.Delete(ctx, userID, id)
}

func (s *TransactionService) Summary(ctx context.Context, userID int64, filter entities.SummaryFilter) (entities.Summary, error) {
	if err := checkDateRange(filter.From, filter.To); err != nil {
		return entities.Summary{}, err
	}

	summary, err := s.repo.Summary(ctx, userID, filter)
	if err != nil {
		return entities.Summary{}, err
	}
	summary.Balance = summary.TotalIncome - summary.TotalExpense
	return summary, nil
}

// validateinput
func validate(in entities.Input) (entities.Input, error) {
	in.Note = strings.TrimSpace(in.Note)
	in.Date = strings.TrimSpace(in.Date)

	switch {
	case in.Amount <= 0:
		return in, &entities.ValidationError{Message: "amount must be greater than 0"}
	case !in.Type.IsValid():
		return in, &entities.ValidationError{Message: "type must be 'income' or 'expense'"}
	case in.Date == "":
		return in, &entities.ValidationError{Message: "date is required"}
	case !validDate(in.Date):
		return in, &entities.ValidationError{Message: "date must be a real day in the form YYYY-MM-DD"}
	case utf8.RuneCountInString(in.Note) > 255:
		return in, &entities.ValidationError{Message: "note must be at most 255 characters"}
	}
	return in, nil
}

// Check if imput string is a real calendar day written as YYYY-MM-DD.
// checked using time.Parse
func validDate(s string) bool {
	_, err := time.Parse(entities.DateLayout, s)
	return err == nil
}

// To make sure the category can be used for this transaction.
// currentCategoryID is the category the transaction already has (0 for a new one).
func (s *TransactionService) checkCategory(
	ctx context.Context,
	userID int64,
	in entities.Input,
	currentCategoryID int64,
) error {
	if in.CategoryID <= 0 {
		return &entities.ValidationError{Message: "category_id is required"}
	}

	c, err := s.categories.GetByID(ctx, userID, in.CategoryID) // ErrCategoryNotFound if not visible
	if err != nil {
		return err
	}
	if c.Type != in.Type {
		return &entities.ValidationError{Message: "category type must match transaction type"}
	}
	// Keeping an archived(soft deleted) category is allowed, but switching to archived is denied.
	if c.IsArchived() && c.ID != currentCategoryID {
		return entities.ErrCategoryArchived
	}
	return nil
}

// 'from' and 'to' dates are iinclusive. Must be in YYYY-MM-DD format. 'from' must not be after 'to'.
func checkDateRange(from, to string) error {
	if from != "" && !validDate(from) {
		return &entities.ValidationError{Message: "from must be a real day in the form YYYY-MM-DD"}
	}
	if to != "" && !validDate(to) {
		return &entities.ValidationError{Message: "to must be a real day in the form YYYY-MM-DD"}
	}
	if from != "" && to != "" && from > to {
		return &entities.ValidationError{Message: "from must not be after to"}
	}
	return nil
}

func checkKeyword(keyword string) error {
	if utf8.RuneCountInString(keyword) > maxKeywordLength {
		return &entities.ValidationError{Message: fmt.Sprintf("keyword must be at most %d characters", maxKeywordLength)}
	}
	return nil
}

// Fills in the default values and checks the paging and sorting values.
// Default sort : by date, newest first order
func normalizeListFilter(f entities.ListFilter) (entities.ListFilter, error) {
	if f.Size == 0 {
		f.Size = defaultPageSize
	}
	if f.Sort == "" {
		f.Sort = entities.SortByDate
	}
	if f.Order == "" {
		f.Order = entities.Desc
	}

	switch {
	case f.Page < 0 || f.Page > maxPage:
		return f, &entities.ValidationError{Message: fmt.Sprintf("page must be between 0 and %d", maxPage)}
	case f.Size < 1 || f.Size > maxPageSize:
		return f, &entities.ValidationError{Message: fmt.Sprintf("size must be between 1 and %d", maxPageSize)}
	case !f.Sort.IsValid():
		return f, &entities.ValidationError{Message: "sort must be 'date' or 'amount'"}
	case !f.Order.IsValid():
		return f, &entities.ValidationError{Message: "order must be 'asc' or 'desc'"}
	}
	return f, nil
}
