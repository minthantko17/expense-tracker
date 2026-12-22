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
	List(ctx context.Context, userID int64, filter entities.ListFilter) (entities.Page[entities.Transaction], error)
	Export(ctx context.Context, userID int64, filter entities.ExportFilter, yield func(entities.Transaction) error) error
	GetByID(ctx context.Context, userID int64, id int64) (entities.Transaction, error)
	Update(ctx context.Context, userID int64, id int64, in entities.Input) (entities.Transaction, error)
	Delete(ctx context.Context, userID int64, id int64) error
	Summary(ctx context.Context, userID int64, filter entities.SummaryFilter) (entities.Summary, error)
}

type categoryService interface {
	List(ctx context.Context, userID int64, typ entities.Type, includeArchived bool) ([]entities.Category, error)
	Create(ctx context.Context, userID int64, typ entities.Type, name string) (entities.Category, error)
	Rename(ctx context.Context, userID, id int64, name string) (entities.Category, error)
	Delete(ctx context.Context, userID, id int64) (entities.DeleteResult, error)
	Restore(ctx context.Context, userID, id int64) (entities.Category, error)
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
	authService        authService
	transactionService transactionService
	categoryService    categoryService
}

func NewGateway(db pinger, as authService, ts transactionService, cs categoryService) *Gateway {
	return &Gateway{
		db:                 db,
		authService:        as,
		transactionService: ts,
		categoryService:    cs,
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
	case errors.Is(err, entities.ErrCategoryNotFound):
		httpx.Error(w, http.StatusNotFound, "category not found")
	case errors.Is(err, entities.ErrSystemCategory):
		httpx.Error(w, http.StatusForbidden, "system category cannot be modified")
	case errors.Is(err, entities.ErrCategoryNameTaken):
		httpx.Error(w, http.StatusConflict, "category name already in use")
	case errors.Is(err, entities.ErrCategoryArchived):
		httpx.Error(w, http.StatusConflict, "category is archived")
	case errors.Is(err, entities.ErrCategoryLimit):
		httpx.Error(w, http.StatusUnprocessableEntity, "category limit reached")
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
