package transaction

import (
	"context"
	"strings"
	"unicode/utf8"
)

type repository interface {
	Create(ctx context.Context, in Input) (Transaction, error)
	List(ctx context.Context, filter ListFilter) ([]Transaction, error)
	GetByID(ctx context.Context, id int64) (Transaction, error)
	Update(ctx context.Context, id int64, in Input) (Transaction, error)
	Delete(ctx context.Context, id int64) error
	Summary(ctx context.Context) (Summary, error)
}

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Service struct {
	repo repository
}

func NewService(repo repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(ctx context.Context, in Input) (Transaction, error) {
	in, err := validate(in)
	if err != nil {
		return Transaction{}, err
	}
	return s.repo.Create(ctx, in)
}

func (s *Service) List(ctx context.Context, filter ListFilter) ([]Transaction, error) {
	if filter.Type != "" && !filter.Type.IsValid() {
		return nil, &ValidationError{"type must be 'income' or 'expense'"}
	}
	return s.repo.List(ctx, filter)
}

func (s *Service) GetByID(ctx context.Context, id int64) (Transaction, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, in Input) (Transaction, error) {
	in, err := validate(in)
	if err != nil {
		return Transaction{}, err
	}
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

func (s *Service) Summary(ctx context.Context) (Summary, error) {
	summary, err := s.repo.Summary(ctx)
	if err != nil {
		return Summary{}, err
	}
	summary.Balance = summary.TotalIncome - summary.TotalExpense
	return summary, nil
}

// validateinput
func validate(in Input) (Input, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Note = strings.TrimSpace(in.Note)

	switch {
	case in.Title == "":
		return in, &ValidationError{"title is required"}
	case utf8.RuneCountInString(in.Title) > 255: // utf8.RuneCountInString counts characters, len() counts bytes
		return in, &ValidationError{"title must be at most 255 characters"}
	case in.Amount <= 0:
		return in, &ValidationError{"amount must be greater than 0"}
	case !in.Type.IsValid():
		return in, &ValidationError{"type must be 'income' or 'expense'"}
	case utf8.RuneCountInString(in.Note) > 255:
		return in, &ValidationError{"note must be at most 255 characters"}
	}
	return in, nil
}
