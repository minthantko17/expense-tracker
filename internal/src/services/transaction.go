package services

import (
	"context"
	"strings"
	"unicode/utf8"

	"expense-tracker/internal/domain/entities"
)

type transactionRepository interface {
	Create(ctx context.Context, in entities.Input) (entities.Transaction, error)
	List(ctx context.Context, filter entities.ListFilter) ([]entities.Transaction, error)
	GetByID(ctx context.Context, id int64) (entities.Transaction, error)
	Update(ctx context.Context, id int64, in entities.Input) (entities.Transaction, error)
	Delete(ctx context.Context, id int64) error
	Summary(ctx context.Context) (entities.Summary, error)
}

type TransactionService struct {
	repo transactionRepository
}

func NewTransactionService(repo transactionRepository) *TransactionService {
	return &TransactionService{repo: repo}
}

func (s *TransactionService) Create(ctx context.Context, in entities.Input) (entities.Transaction, error) {
	in, err := validate(in)
	if err != nil {
		return entities.Transaction{}, err
	}
	return s.repo.Create(ctx, in)
}

func (s *TransactionService) List(ctx context.Context, filter entities.ListFilter) ([]entities.Transaction, error) {
	if filter.Type != "" && !filter.Type.IsValid() {
		return nil, &entities.ValidationError{Message: "type must be 'income' or 'expense'"}
	}
	return s.repo.List(ctx, filter)
}

func (s *TransactionService) GetByID(ctx context.Context, id int64) (entities.Transaction, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *TransactionService) Update(ctx context.Context, id int64, in entities.Input) (entities.Transaction, error) {
	in, err := validate(in)
	if err != nil {
		return entities.Transaction{}, err
	}
	return s.repo.Update(ctx, id, in)
}

func (s *TransactionService) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func (s *TransactionService) Summary(ctx context.Context) (entities.Summary, error) {
	summary, err := s.repo.Summary(ctx)
	if err != nil {
		return entities.Summary{}, err
	}
	summary.Balance = summary.TotalIncome - summary.TotalExpense
	return summary, nil
}

// validateinput
func validate(in entities.Input) (entities.Input, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Note = strings.TrimSpace(in.Note)

	switch {
	case in.Title == "":
		return in, &entities.ValidationError{Message: "title is required"}
	case utf8.RuneCountInString(in.Title) > 255: // utf8.RuneCountInString counts characters, len() counts bytes
		return in, &entities.ValidationError{Message: "title must be at most 255 characters"}
	case in.Amount <= 0:
		return in, &entities.ValidationError{Message: "amount must be greater than 0"}
	case !in.Type.IsValid():
		return in, &entities.ValidationError{Message: "type must be 'income' or 'expense'"}
	case utf8.RuneCountInString(in.Note) > 255:
		return in, &entities.ValidationError{Message: "note must be at most 255 characters"}
	}
	return in, nil
}
