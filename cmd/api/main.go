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
	"expense-tracker/internal/docs"
	"expense-tracker/internal/domain/datasources"
	"expense-tracker/internal/domain/repositories"
	"expense-tracker/internal/health"
	"expense-tracker/internal/src/middlewares"
	"expense-tracker/internal/src/services"
	"expense-tracker/internal/transaction"
)

func main() {
	cfg := configuration.Load()
	db, err := datasources.Connect(cfg.DSN())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()
	log.Println("Connected to database")

	mux := http.NewServeMux()
	health.NewHandler(db).RegisterRoutes(mux)
	docs.NewHandler().RegisterRoutes(mux)

	transactionRepo := repositories.NewTransactionRepository(db)
	transactionSvc := services.NewTransactionService(transactionRepo)
	transactionHandler := transaction.NewHandler(transactionSvc)
	transactionHandler.RegisterRoutes(mux)

	srv := &http.Server{
		Addr:              ":" + cfg.AppPort,
		Handler:           middlewares.Logger(mux),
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
