package services

import (
	"context"

	"expense-tracker/internal/domain/entities"
)

type fakeTransactionRepo struct {
	transactionRepository

	tx        entities.Transaction // what to return on success (single)
	err       error
	calls     int
	gotID     int64
	gotUserID int64
	gotInput  entities.Input

	txs       []entities.Transaction // what List returns on success
	summary   entities.Summary       // what Summary returns on success
	gotFilter entities.ListFilter
}

func (f *fakeTransactionRepo) Create(ctx context.Context, userID int64, in entities.Input) (entities.Transaction, error) {
	f.calls++
	f.gotUserID = userID
	f.gotInput = in
	return f.tx, f.err
}

func (f *fakeTransactionRepo) Update(ctx context.Context, userID int64, id int64, in entities.Input) (entities.Transaction, error) {
	f.calls++
	f.gotID = id
	f.gotUserID = userID
	f.gotInput = in
	return f.tx, f.err
}

func (f *fakeTransactionRepo) List(ctx context.Context, userID int64, filter entities.ListFilter) ([]entities.Transaction, error) {
	f.calls++
	f.gotUserID = userID
	f.gotFilter = filter
	return f.txs, f.err
}

func (f *fakeTransactionRepo) GetByID(ctx context.Context, userID int64, id int64) (entities.Transaction, error) {
	f.calls++
	f.gotUserID = userID
	f.gotID = id
	return f.tx, f.err
}

func (f *fakeTransactionRepo) Delete(ctx context.Context, userID int64, id int64) error {
	f.calls++
	f.gotUserID = userID
	f.gotID = id
	return f.err
}

func (f *fakeTransactionRepo) Summary(ctx context.Context, userID int64) (entities.Summary, error) {
	f.calls++
	f.gotUserID = userID
	return f.summary, f.err
}
