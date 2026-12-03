package services

import (
	"context"

	"expense-tracker/internal/domain/entities"
)

type fakeTransactionRepo struct {
	transactionRepository

	tx        entities.Transaction // what to return on success
	err       error
	calls     int
	gotUserID int64
	gotInput  entities.Input
}

func (f *fakeTransactionRepo) Create(ctx context.Context, userID int64, in entities.Input) (entities.Transaction, error) {
	f.calls++
	f.gotUserID = userID
	f.gotInput = in
	return f.tx, f.err
}
