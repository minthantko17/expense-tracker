package repositories

import (
	"context"
	"database/sql"
	"errors"

	"expense-tracker/internal/domain/entities"

	"github.com/go-sql-driver/mysql"
)

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(ctx context.Context, email, passwordHash string) (entities.User, error) {
	res, err := r.db.ExecContext(
		ctx,
		`INSERT INTO users (email, password_hash) VALUES (?, ?)`,
		email, passwordHash,
	)
	if err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1062 { // duplicate entry
			return entities.User{}, entities.ErrEmailTaken
		}
		return entities.User{}, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return entities.User{}, err
	}

	return r.GetByID(ctx, id)
}

func (r *UserRepository) GetByEmail(ctx context.Context, email string) (entities.User, error) {
	return r.getOne(ctx, `WHERE email = ?`, email)
}

func (r *UserRepository) GetByID(ctx context.Context, id int64) (entities.User, error) {
	return r.getOne(ctx, `WHERE id = ?`, id)
}

// private helper
func (r *UserRepository) getOne(ctx context.Context, where string, arg any) (entities.User, error) {
	var u entities.User
	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, email, password_hash, created_at FROM users `+where,
		arg,
	).Scan(&u.ID, &u.Email, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return entities.User{}, entities.ErrUserNotFound
	}

	return u, err
}
