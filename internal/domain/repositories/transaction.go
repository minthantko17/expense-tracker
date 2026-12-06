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

func (r *TransactionRepository) Create(ctx context.Context, userID int64, in entities.Input) (entities.Transaction, error) {
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO transactions (user_id, title, amount, type, note) VALUES (?, ?, ?, ?, ?)`,
		userID, in.Title, in.Amount, in.Type, in.Note,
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
	query := `SELECT id, title, amount, type, note, created_at FROM transactions WHERE user_id = ?`
	args := []any{userID}
	if filter.Type != "" {
		query += ` AND type = ?`
		args = append(args, filter.Type)
	}
	query += ` ORDER BY created_at DESC, id DESC`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []entities.Transaction{}
	for rows.Next() {
		var t entities.Transaction
		if err := rows.Scan(&t.ID, &t.Title, &t.Amount, &t.Type, &t.Note, &t.CreatedAt); err != nil {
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
	var t entities.Transaction
	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, title, amount, type, note, created_at FROM
		transactions WHERE id=? AND user_id=?`,
		id, userID,
	).Scan(&t.ID, &t.Title, &t.Amount, &t.Type, &t.Note, &t.CreatedAt)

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
		SET title = ?, amount = ?, type = ?, note = ? WHERE id = ? AND user_id = ?`,
		in.Title, in.Amount, in.Type, in.Note, id, userID,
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
