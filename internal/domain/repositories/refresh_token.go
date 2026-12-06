package repositories

import (
	"context"
	"database/sql"
	"errors"
	"expense-tracker/internal/domain/entities"
	"time"
)

type RefreshTokenRepository struct {
	db *sql.DB
}

func NewRefreshTokenRepository(db *sql.DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{db: db}
}

func (r *RefreshTokenRepository) Create(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error {
	_, err := r.db.ExecContext(
		ctx,
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at) VALUES (?, ?, ?)`,
		userID, tokenHash, expiresAt,
	)
	return err
}

// Returns token only if it is not revoked and not expired
func (r *RefreshTokenRepository) GetValid(ctx context.Context, tokenHash string) (entities.RefreshToken, error) {
	var token entities.RefreshToken
	err := r.db.QueryRowContext(
		ctx,
		`SELECT id, user_id, expires_at FROM refresh_tokens
		WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > UTC_TIMESTAMP()`, // NOW() use DB session timezone, UTC_TIMESTAMP() uses UTC, GO driver read and write as UTC
		tokenHash,
	).Scan(&token.ID, &token.UserID, &token.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return entities.RefreshToken{}, entities.ErrInvalidToken
	}

	return token, err
}

// Marks token as used/cancelled
func (r *RefreshTokenRepository) Revoke(ctx context.Context, tokenHash string) (bool, error) {
	res, err := r.db.ExecContext(
		ctx,
		`UPDATE refresh_tokens SET revoked_at = UTC_TIMESTAMP()
  	WHERE token_hash = ? AND revoked_at IS NULL`,
		tokenHash,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
