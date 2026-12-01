package entities

import "time"

type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"` // "-" = never put in JSON
	CreatedAt    time.Time `json:"created_at"`
}

type RefreshToken struct {
	ID        int64
	UserID    int64
	ExpiresAt time.Time
}
