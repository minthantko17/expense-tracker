package gateways

import (
	"context"
	"errors"
	"log"
	"net/http"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/src/httpx"
)

type transactionService interface {
	Create(ctx context.Context, input entities.Input) (entities.Transaction, error)
	List(ctx context.Context, filter entities.ListFilter) ([]entities.Transaction, error)
	GetByID(ctx context.Context, id int64) (entities.Transaction, error)
	Update(ctx context.Context, id int64, in entities.Input) (entities.Transaction, error)
	Delete(ctx context.Context, id int64) error
	Summary(ctx context.Context) (entities.Summary, error)
}

type authService interface {
	Register(ctx context.Context, in entities.Credentials) (entities.User, error)
	Login(ctx context.Context, in entities.Credentials) (entities.TokenPair, error)
	Refresh(ctx context.Context, rawToken string) (entities.TokenPair, error)
	Logout(ctx context.Context, rawToken string) error
	ParseAccessToken(token string) (int64, error)
}

type pinger interface {
	PingContext(ctx context.Context) error
}

type Gateway struct {
	db                 pinger
	transactionService transactionService
	authService        authService
}

func NewGateway(db pinger, as authService, ts transactionService) *Gateway {
	return &Gateway{
		db:                 db,
		authService:        as,
		transactionService: ts,
	}
}

// convert to http errors
func writeError(w http.ResponseWriter, err error) {
	var validationError *entities.ValidationError
	switch {
	case errors.Is(err, entities.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "transaction not found")
	case errors.As(err, &validationError):
		httpx.Error(w, http.StatusBadRequest, validationError.Message)
	case errors.Is(err, entities.ErrEmailTaken):
		httpx.Error(w, http.StatusConflict, "email already registered")
	case errors.Is(err, entities.ErrInvalidCredentials):
		httpx.Error(w, http.StatusUnauthorized, "invalid email or password")
	case errors.Is(err, entities.ErrInvalidToken):
		httpx.Error(w, http.StatusUnauthorized, "invalid or expired token")
	default:
		log.Printf("internal server error: %v", err)
		httpx.Error(w, http.StatusInternalServerError, "internal server error")
	}
}
