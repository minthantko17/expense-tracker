// Package app builds the HTTP handler: repositories -> services -> gateway.
// main and the integration tests both call it, so they use the same wiring.
package app

import (
	"database/sql"
	"net/http"

	"expense-tracker/internal/configuration"
	"expense-tracker/internal/domain/repositories"
	"expense-tracker/internal/src/gateways"
	"expense-tracker/internal/src/services"
)

// Wires every layer on the given database. It uses only theJWT secret and token lifetimes from cfg.
func NewHandler(db *sql.DB, cfg configuration.Config) http.Handler {
	userRepo := repositories.NewUserRepository(db)
	refreshTokenRepo := repositories.NewRefreshTokenRepository(db)
	authSvc := services.NewAuthService(userRepo, refreshTokenRepo, cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)

	categoryRepo := repositories.NewCategoryRepository(db)
	categorySvc := services.NewCategoryService(categoryRepo)

	transactionRepo := repositories.NewTransactionRepository(db)
	transactionSvc := services.NewTransactionService(transactionRepo, categoryRepo)

	return gateways.NewGateway(
		db,
		authSvc,
		transactionSvc,
		categorySvc,
	).Handler()
}
