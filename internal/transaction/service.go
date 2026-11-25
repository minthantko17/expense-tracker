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
