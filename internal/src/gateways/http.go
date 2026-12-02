package gateways

import (
	"context"
	"errors"
	"log"
	"net/http"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/src/httpx"
	"expense-tracker/internal/src/middlewares"
)

type transactionService interface {
	Create(ctx context.Context, userID int64, input entities.Input) (entities.Transaction, error)
	List(ctx context.Context, userID int64, filter entities.ListFilter) ([]entities.Transaction, error)
	GetByID(ctx context.Context, userID int64, id int64) (entities.Transaction, error)
	Update(ctx context.Context, userID int64, id int64, in entities.Input) (entities.Transaction, error)
	Delete(ctx context.Context, userID int64, id int64) error
	Summary(ctx context.Context, userID int64) (entities.Summary, error)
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

// Read user id from request context (stored by Auth middleware)
func currentUserID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := middlewares.UserID(r.Context())
	if !ok {
		httpx.Error(w, http.StatusUnauthorized, "not authenticated")
		return 0, false
	}
	return id, true
}
