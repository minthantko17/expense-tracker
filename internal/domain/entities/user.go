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

// Request body for register and login
type Credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Return when login and refresh
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"` // access token lifetime (in seconds)
}
