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

type pinger interface {
	PingContext(ctx context.Context) error
}

type Gateway struct {
	db                 pinger
	transactionService transactionService
}

func NewGateway(db pinger, ts transactionService) *Gateway {
	return &Gateway{
		db:                 db,
		transactionService: ts,
	}
}
