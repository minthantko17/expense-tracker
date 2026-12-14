package repositories

import (
	"context"
	"database/sql"
	"errors"
	"expense-tracker/internal/domain/entities"
)

type TransactionRepository struct {
	db *sql.DB
}

func NewTransactionRepository(db *sql.DB) *TransactionRepository {
	return &TransactionRepository{db: db}
}

const transactionSelect = `
	SELECT t.id, t.amount, t.type, DATE_FORMAT(t.date, '%Y-%m-%d'), t.note, t.created_at,
    c.id, c.name, c.archived_at IS NOT NULL
	FROM transactions t
	JOIN categories c ON c.id = t.category_id` // c.archived_at IS NOT NULL is computed by MySQL as 0 or 1

func scanTransaction(s scanner) (entities.Transaction, error) {
	var t entities.Transaction
	err := s.Scan(
		&t.ID, &t.Amount, &t.Type, &t.Date, &t.Note, &t.CreatedAt,
		&t.Category.ID, &t.Category.Name, &t.Category.IsArchived,
	)
	return t, err
}

func (r *TransactionRepository) Create(ctx context.Context, userID int64, in entities.Input) (entities.Transaction, error) {
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO transactions (user_id, category_id, amount, type, date, note) VALUES (?, ?, ?, ?, ?, ?)`,
		userID, in.CategoryID, in.Amount, in.Type, in.Date, in.Note,
	)
	if err != nil {
		return entities.Transaction{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return entities.Transaction{}, err
	}
	return r.GetByID(ctx, userID, id)
}

func (r *TransactionRepository) List(ctx context.Context, userID int64, filter entities.ListFilter) ([]entities.Transaction, error) {
	query := transactionSelect + ` WHERE t.user_id = ?`
	args := []any{userID}
	if filter.Type != "" {
		query += ` AND t.type = ?`
		args = append(args, filter.Type)
	}
	if filter.CategoryID != 0 {
		query += ` AND t.category_id = ?`
		args = append(args, filter.CategoryID)
	}
	query += ` ORDER BY t.date DESC, t.created_at DESC, t.id DESC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []entities.Transaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (r *TransactionRepository) GetByID(ctx context.Context, userID int64, id int64) (entities.Transaction, error) {
	t, err := scanTransaction(
		r.db.QueryRowContext(
			ctx,
			transactionSelect+` WHERE t.id = ? AND t.user_id = ?`,
			id, userID,
		),
	)
	if errors.Is(err, sql.ErrNoRows) {
		return entities.Transaction{}, entities.ErrNotFound
	}
	if err != nil {
		return entities.Transaction{}, err
	}
	return t, nil
}

func (r *TransactionRepository) Update(ctx context.Context, userID int64, id int64, in entities.Input) (entities.Transaction, error) {
	_, err := r.db.ExecContext(
		ctx,
		`UPDATE transactions 
		SET category_id = ?, amount = ?, type = ?, date = ?, note = ? WHERE id = ? AND user_id = ?`,
		in.CategoryID, in.Amount, in.Type, in.Date, in.Note, id, userID,
	)
	if err != nil {
		return entities.Transaction{}, err
	}

	return r.GetByID(ctx, userID, id)
}

func (r *TransactionRepository) Delete(ctx context.Context, userID int64, id int64) error {
	res, err := r.db.ExecContext(
		ctx,
		`DELETE FROM transactions WHERE id = ? AND user_id = ?`,
		id, userID,
	)
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return entities.ErrNotFound
	}
	return nil
}

func (r *TransactionRepository) Summary(ctx context.Context, userID int64) (entities.Summary, error) {
	var summary entities.Summary
	err := r.db.QueryRowContext(
		ctx,
		`SELECT
    CAST(COALESCE(SUM(CASE WHEN type = 'income'  THEN amount END), 0) AS SIGNED),
		CAST(COALESCE(SUM(CASE WHEN type = 'expense' THEN amount END), 0) AS SIGNED)
		FROM transactions WHERE user_id = ?`,
		userID,
	).Scan(&summary.TotalIncome, &summary.TotalExpense)
	if err != nil {
		return entities.Summary{}, err
	}
	return summary, nil
}
