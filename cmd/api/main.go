package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"expense-tracker/internal/configuration"
	"expense-tracker/internal/domain/datasources"
	"expense-tracker/internal/domain/repositories"
	"expense-tracker/internal/src/gateways"
	"expense-tracker/internal/src/services"
)

func main() {
	cfg := configuration.Load()
	if len(cfg.JWTSecret) < 32 {
		log.Fatal("JWT_SECRET must be at least 32 characters (try: openssl rand -hex 32)")
	}
	db, err := datasources.Connect(cfg.DSN())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()
	log.Println("Connected to database")

	userRepo := repositories.NewUserRepository(db)
	refreshTokenRepo := repositories.NewRefreshTokenRepository(db)
	authSvc := services.NewAuthService(userRepo, refreshTokenRepo, cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	transactionRepo := repositories.NewTransactionRepository(db)
	transactionSvc := services.NewTransactionService(transactionRepo)
	gateway := gateways.NewGateway(db, authSvc, transactionSvc)

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort, //because format is like :8080
		Handler:           gateway.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// register signal handling
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop() // cleanup signal noti

	// separate goroutine for running server
	go func() {
		log.Printf("Listening to port: %s", cfg.AppPort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// waiting for termination signal
	<-ctx.Done()
	log.Printf("Shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("Error in shutting down: %v", err)
	}
	log.Print("Exited.")
}
