package entities

import "errors"

var (
	ErrNotFound           = errors.New("transaction not found")
	ErrUserNotFound       = errors.New("user not found")
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired token")
	ErrCategoryNotFound   = errors.New("category not found")
	ErrCategoryNameTaken  = errors.New("category name already in use")
	ErrCategoryInUse      = errors.New("category is used by transactions")
	ErrSystemCategory     = errors.New("system category cannot be modified")
	ErrCategoryArchived   = errors.New("category is archived")
	ErrCategoryLimit      = errors.New("category limit reached")
)

// ValidationError is returned when the client sent bad data (HTTP 400)
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}
