package repositories

import (
	"context"
	"database/sql"
	"errors"
	"strings"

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

// Return items[] for the page, overall total items, err
func (r *TransactionRepository) List(
	ctx context.Context,
	userID int64,
	filter entities.ListFilter,
) ([]entities.Transaction, int, error) {
	// WHERE clause
	where := ` WHERE t.user_id = ?`
	args := []any{userID}
	// Type
	if filter.Type != "" {
		where += ` AND t.type = ?`
		args = append(args, filter.Type)
	}
	// Category
	if filter.CategoryID != 0 {
		where += ` AND t.category_id = ?`
		args = append(args, filter.CategoryID)
	}
	// Date range
	if filter.From != "" {
		where += ` AND t.date >= ?`
		args = append(args, filter.From)
	}
	if filter.To != "" {
		where += ` AND t.date <= ?`
		args = append(args, filter.To)
	}
	// Keyword
	if filter.Keyword != "" {
		where += ` AND (t.note LIKE ? OR c.name LIKE ?)`
		pattern := likePattern(filter.Keyword)
		args = append(args, pattern, pattern)
	}

	// total rows counts in db
	var total int
	if err := r.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM transactions t JOIN categories c ON c.id = t.category_id`+where,
		args...,
	).Scan(&total); err != nil {
		return nil, 0, err
	}

	// rows for this page
	query := transactionSelect + where + ` ORDER BY ` + listOrderBy(filter) + ` LIMIT ? OFFSET ?`
	args = append(args, filter.Size, (filter.Page-1)*filter.Size)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []entities.Transaction{}
	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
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

// Includes user's transactions per category according tofilter
func (r *TransactionRepository) Summary(ctx context.Context, userID int64, filter entities.SummaryFilter) (entities.Summary, error) {
	query := `SELECT c.id, c.name, c.type, c.archived_at IS NOT NULL, CAST(SUM(t.amount) AS SIGNED),
						COUNT(*)
						FROM transactions t
						JOIN categories c ON c.id = t.category_id
						WHERE t.user_id = ?`
	args := []any{userID}
	if filter.From != "" {
		query += ` AND t.date >= ?`
		args = append(args, filter.From)
	}
	if filter.To != "" {
		query += ` AND t.date <= ?`
		args = append(args, filter.To)
	}
	query += ` GROUP BY c.id, c.name, c.type, c.archived_at ORDER BY SUM(t.amount) DESC, c.id`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return entities.Summary{}, err
	}
	defer rows.Close()

	summary := entities.Summary{ByCategory: []entities.CategoryTotal{}} // [] for json
	for rows.Next() {
		var c entities.CategoryTotal
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.IsArchived, &c.Total, &c.Count); err != nil {
			return entities.Summary{}, err
		}
		if c.Type == entities.Income {
			summary.TotalIncome += c.Total
		} else {
			summary.TotalExpense += c.Total
		}
		summary.ByCategory = append(summary.ByCategory, c)
	}
	if err := rows.Err(); err != nil {
		return entities.Summary{}, err
	}
	return summary, nil
}

// How many rows match the filter for the export
func (r *TransactionRepository) Count(ctx context.Context, userID int64, filter entities.ExportFilter) (int, error) {
	where, args := exportWhere(userID, filter)

	var total int
	err := r.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM transactions t JOIN categories c ON c.id = t.category_id`+where,
		args...,
	).Scan(&total)
	return total, err
}

// Reads matching rows one at a time and gives each one to yield. Nothing is collected in memory.
// NOTE: the first error from yield stop the reading
func (r *TransactionRepository) Stream(
	ctx context.Context,
	userID int64,
	filter entities.ExportFilter,
	limit int,
	yield func(entities.Transaction) error,
) error {
	where, args := exportWhere(userID, filter)
	query := transactionSelect + where + ` ORDER BY ` + exportOrderBy(filter) + ` LIMIT ?`
	args = append(args, limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		t, err := scanTransaction(rows)
		if err != nil {
			return err
		}
		if err := yield(t); err != nil {
			return err
		}
	}
	return rows.Err()
}

// --- helper ---

// Builds value for ORDER BY of the list.
// Most recent value come first for tie cases.
func listOrderBy(f entities.ListFilter) string {
	dir := "DESC" // default desc
	if f.Order == entities.Asc {
		dir = "ASC"
	}
	if f.Sort == entities.SortByAmount {
		return "t.amount " + dir + ", t.date DESC, t.created_at DESC, t.id DESC"
	}

	return "t.date " + dir + ", t.created_at DESC, t.id DESC"
}

// Buuild value for ORDER BY of the export (rn same as list tho)
func exportOrderBy(f entities.ExportFilter) string {
	dir := "DESC"
	if f.Order == entities.Asc {
		dir = "ASC"
	}
	if f.Sort == entities.SortByAmount {
		return "t.amount " + dir + ", t.date DESC, t.created_at DESC, t.id DESC"
	}
	return "t.date " + dir + ", t.created_at DESC, t.id DESC"
}

// Reusable WHERE clause for export
func exportWhere(userID int64, filter entities.ExportFilter) (string, []any) {
	where := ` WHERE t.user_id = ?`
	args := []any{userID}
	if filter.Type != "" {
		where += ` AND t.type = ?`
		args = append(args, filter.Type)
	}
	if filter.CategoryID != 0 {
		where += ` AND t.category_id = ?`
		args = append(args, filter.CategoryID)
	}
	if filter.From != "" {
		where += ` AND t.date >= ?`
		args = append(args, filter.From)
	}
	if filter.To != "" {
		where += ` AND t.date <= ?`
		args = append(args, filter.To)
	}
	if filter.Keyword != "" {
		where += ` AND (t.note LIKE ? OR c.name LIKE ?)`
		pattern := likePattern(filter.Keyword)
		args = append(args, pattern, pattern)
	}
	return where, args
}

// Turns user's keyword into LIKE pattern that finds it anywhere in the text.
// In LIKE, % and _ are wildcards, so they are escaped (with \) to be searched as normal characters.
func likePattern(keyword string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(keyword)
	return "%" + escaped + "%"
}
