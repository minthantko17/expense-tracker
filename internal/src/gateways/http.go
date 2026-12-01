package gateways

import (
	"context"

	"expense-tracker/internal/domain/entities"
)

type transactionService interface {
	Create(ctx context.Context, input entities.Input) (entities.Transaction, error)
	List(ctx context.Context, filter entities.ListFilter) ([]entities.Transaction, error)
	GetByID(ctx context.Context, id int64) (entities.Transaction, error)
	Update(ctx context.Context, id int64, in entities.Input) (entities.Transaction, error)
	Delete(ctx context.Context, id int64) error
	Summary(ctx context.Context) (entities.Summary, error)
}

type authService interface {
	Register(ctx context.Context, in entities.Credentials) (entities.User, error)
	Login(ctx context.Context, in entities.Credentials) (entities.TokenPair, error)
	Refresh(ctx context.Context, rawToken string) (entities.TokenPair, error)
	Logout(ctx context.Context, rawToken string) error
}

type pinger interface {
	PingContext(ctx context.Context) error
}

type Gateway struct {
	db                 pinger
	transactionService transactionService
	authService        authService
}

func NewGateway(db pinger, as authService, ts transactionService) *Gateway {
	return &Gateway{
		db:                 db,
		authService:        as,
		transactionService: ts,
	}
}
