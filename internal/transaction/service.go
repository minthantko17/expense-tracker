package transaction

import (
	"context"
)

type repository interface {
	Create(ctx context.Context, in Input) (Transaction, error)
	List(ctx context.Context) ([]Transaction, error)
	GetByID(ctx context.Context, id int64) (Transaction, error)
	Update(ctx context.Context, id int64, in Input) (Transaction, error)
	Delete(ctx context.Context, id int64) error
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
	return s.repo.Create(ctx, in)
}

func (s *Service) List(ctx context.Context) ([]Transaction, error) {
	return s.repo.List(ctx)
}

func (s *Service) GetByID(ctx context.Context, id int64) (Transaction, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, in Input) (Transaction, error) {
	return s.repo.Update(ctx, id, in)
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}
