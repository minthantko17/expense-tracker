// Command seed adds demo users and transactions to an empty development database.
// Seed command: make db-seed
//
// It goes through the real services, so passwords are hashed and every value is
// validated exactly as when the API is used.
package main

import (
	"context"
	"log"
	"time"

	"expense-tracker/internal/configuration"
	"expense-tracker/internal/domain/datasources"
	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/domain/repositories"
	"expense-tracker/internal/src/services"
)

type demoTransaction struct {
	title   string
	amount  int64 // cents: 1250 = 12.50
	typ     entities.Type
	note    string
	daysAgo int
}

type demoUser struct {
	email        string
	password     string
	transactions []demoTransaction
}

var demoUsers = []demoUser{
	{"alice@example.com", "password123", []demoTransaction{
		{"Salary", 300000, entities.Income, "December", 10},
		{"Rent", 120000, entities.Expense, "December", 9},
		{"Groceries", 8550, entities.Expense, "weekly shop", 5},
		{"Freelance", 75000, entities.Income, "logo design", 3},
		{"Internet", 5000, entities.Expense, "monthly", 2},
		{"Coffee", 450, entities.Expense, "", 1},
	}},
	{"bob@example.com", "password123", []demoTransaction{
		{"Salary", 250000, entities.Income, "", 7},
		{"Bus pass", 3000, entities.Expense, "", 4},
	}},
	// the example user of the Swagger docs
	{"me@example.com", "my-password-123!", []demoTransaction{
		{"Salary", 500000, entities.Income, "December", 6},
		{"Gift", 10000, entities.Income, "birthday", 4},
		{"Taxi", 2300, entities.Expense, "airport", 2},
		{"Lunch", 1250, entities.Expense, "noodles", 1},
	}},
}

func main() {
	ctx := context.Background()
	cfg := configuration.Load()

	db, err := datasources.Connect(cfg.DSN())
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	// Only seed an empty database. Abort if there are already users.
	var users int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		log.Fatalf("Failed to count users: %v", err)
	}
	if users != 0 {
		log.Fatalf("database is not empty (%d users). Run 'make db-reset' first.", users)
	}

	authSvc := services.NewAuthService(
		repositories.NewUserRepository(db),
		repositories.NewRefreshTokenRepository(db),
		cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL,
	)
	transactionSvc := services.NewTransactionService(
		repositories.NewTransactionRepository(db),
		repositories.NewCategoryRepository(db),
	)

	count := 0
	for _, u := range demoUsers {
		user, err := authSvc.Register(ctx, entities.Credentials{Email: u.email, Password: u.password})
		if err != nil {
			log.Fatalf("Failed to register %s: %v", u.email, err)
		}

		for _, t := range u.transactions {
			created, err := transactionSvc.Create(ctx, user.ID, entities.Input{
				Title: t.title, Amount: t.amount, Type: t.typ, Note: t.note,
			})
			if err != nil {
				log.Fatalf("Failed to create %q for %s: %v", t.title, u.email, err)
			}

			// the service sets created_at to now, so move it back to make the lists look real
			createdAt := time.Now().UTC().AddDate(0, 0, -t.daysAgo)
			if _, err := db.ExecContext(ctx, `UPDATE transactions SET created_at = ? WHERE id = ?`, createdAt, created.ID); err != nil {
				log.Fatalf("Failed to set the date of %q: %v", t.title, err)
			}
			count++
		}
	}
	log.Printf("Seeded %d users and %d transactions (logins are in cmd/seed/main.go)", len(demoUsers), count)
}
