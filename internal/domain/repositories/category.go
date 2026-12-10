package repositories

import (
	"context"
	"database/sql"
	"errors"

	"expense-tracker/internal/domain/entities"

	"github.com/go-sql-driver/mysql"
)

type CategoryRepository struct {
	db *sql.DB
}

func NewCategoryRepository(db *sql.DB) *CategoryRepository {
	return &CategoryRepository{db: db}
}

const categoryColumns = `id, user_id, type, name, archived_at, created_at`

// helper scanner to reuse
type scanner interface {
	Scan(dest ...any) error
}

func scanCategory(s scanner) (entities.Category, error) {
	var c entities.Category
	err := s.Scan(&c.ID, &c.UserID, &c.Type, &c.Name, &c.ArchivedAt, &c.CreatedAt)
	return c, err
}

func (r *CategoryRepository) List(
	ctx context.Context,
	userID int64,
	transactionType entities.Type,
	includeArchived bool,
) ([]entities.Category, error) {
	query := `SELECT ` + categoryColumns + ` FROM categories WHERE (user_id is NULL or user_id = ?)`
	args := []any{userID}
	if transactionType != "" {
		query += ` AND type = ?`
		args = append(args, transactionType)
	}

	if !includeArchived {
		query += ` AND archived_at is NULL`
	}

	// sort system categories first (user_id is null for system categories)
	query += ` ORDER BY user_id IS NOT NULL, name`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []entities.Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *CategoryRepository) GetByID(ctx context.Context, userID, id int64) (entities.Category, error) {
	c, err := scanCategory(r.db.QueryRowContext(
		ctx,
		`SELECT `+categoryColumns+` FROM categories WHERE id = ? AND (user_id is NULL or user_id = ?)`,
		id, userID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return entities.Category{}, entities.ErrCategoryNotFound
	}
	return c, err
}

// Looks for visible categor with name and type.
// NOTE: comparision ignore case (because of column collation)
func (r *CategoryRepository) FindByName(
	ctx context.Context,
	userID int64,
	transactionType entities.Type,
	name string,
) (entities.Category, error) {
	c, err := scanCategory(r.db.QueryRowContext(
		ctx,
		`SELECT `+categoryColumns+` FROM categories
		WHERE type = ? AND name = ? AND (user_id IS NULL or user_id = ?) LIMIT 1`,
		transactionType, name, userID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return entities.Category{}, entities.ErrCategoryNotFound
	}
	return c, err
}

// Counts user's own active custom categories
func (r *CategoryRepository) CountActive(ctx context.Context, userID int64) (int, error) {
	var n int
	err := r.db.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM categories WHERE user_id = ? and archived_at IS NULL`,
		userID,
	).Scan(&n)
	return n, err
}

func (r *CategoryRepository) Create(
	ctx context.Context,
	userID int64,
	transactionType entities.Type,
	name string,
) (entities.Category, error) {
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO categories (user_id, type, name) VALUES (?, ?, ?)`,
		userID, transactionType, name,
	)
	if err != nil {
		return entities.Category{}, mapCategoryErr(err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return entities.Category{}, err
	}
	return r.GetByID(ctx, userID, id)
}

// Can only rename user's own category. Cannot rename system category
func (r *CategoryRepository) Rename(
	ctx context.Context,
	userID, id int64,
	name string,
) (entities.Category, error) {
	_, err := r.db.ExecContext(
		ctx,
		`UPDATE categories SET name = ? WHERE id = ? AND user_id = ?`,
		name, id, userID,
	)
	if err != nil {
		return entities.Category{}, mapCategoryErr(err)
	}
	return r.GetByID(ctx, userID, id)
}

// Delete rows only if NO transaction use the category
func (r *CategoryRepository) Delete(ctx context.Context, userID, id int64) error {
	res, err := r.db.ExecContext(
		ctx,
		`DELETE FROM categories WHERE id = ? AND user_id = ?`,
		id, userID,
	)
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1451 { // still used by transaction (row is referenced err)
			return entities.ErrCategoryInUse
		}
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return entities.ErrCategoryNotFound
	}
	return nil
}

func (r *CategoryRepository) Archive(ctx context.Context, userID, id int64) error {
	_, err := r.db.ExecContext(
		ctx,
		`UPDATE categories SET archived_at = COALESCE(archived_at, UTC_TIMESTAMP())
		WHERE id = ? AND user_id = ?`, // COALESCE keeps original tiime if already archived (for idempotent)
		id, userID,
	)
	return err
}

func (r *CategoryRepository) Restore(ctx context.Context, userID, id int64) (entities.Category, error) {
	_, err := r.db.ExecContext(
		ctx,
		`UPDATE categories SET archived_at = NULL WHERE id = ? AND user_id = ?`,
		id, userID,
	)
	if err != nil {
		return entities.Category{}, err
	}
	return r.GetByID(ctx, userID, id)
}

func mapCategoryErr(err error) error {
	var me *mysql.MySQLError
	if errors.As(err, &me) && me.Number == 1062 { // duplicate entry
		return entities.ErrCategoryNameTaken
	}
	return err
}
