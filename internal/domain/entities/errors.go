package entities

import "errors"

var ErrNotFound = errors.New("transaction not found")

// ValidationError is returned when the client sent bad data (HTTP 400)
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}
