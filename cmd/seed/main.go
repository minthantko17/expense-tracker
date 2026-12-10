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
	title    string
	amount   int64 // cents: 1250 = 12.50
	typ      entities.Type
	category string // name of a system category, or one of the user's custom ones
	note     string
	daysAgo  int
}

type demoCategory struct {
	typ  entities.Type
	name string
}

type demoUser struct {
	email        string
	password     string
	categories   []demoCategory // custom categories, created before the transactions
	transactions []demoTransaction
}

var demoUsers = []demoUser{
	{"alice@example.com", "password123",
		[]demoCategory{{entities.Expense, "Coffee"}},
		[]demoTransaction{
			{"Salary", 300000, entities.Income, "Salary", "December", 10},
			{"Rent", 120000, entities.Expense, "Housing & Rent", "December", 9},
			{"Groceries", 8550, entities.Expense, "Groceries", "weekly shop", 5},
			{"Freelance", 75000, entities.Income, "Freelance", "logo design", 3},
			{"Internet", 5000, entities.Expense, "Utilities", "monthly", 2},
			{"Coffee", 450, entities.Expense, "Coffee", "", 1},
		}},
	{"bob@example.com", "password123", nil,
		[]demoTransaction{
			{"Salary", 250000, entities.Income, "Salary", "", 7},
			{"Bus pass", 3000, entities.Expense, "Transport", "", 4},
		}},
	// the example user of the Swagger docs
	{"me@example.com", "my-password-123!", nil,
		[]demoTransaction{
			{"Salary", 500000, entities.Income, "Salary", "December", 6},
			{"Gift", 10000, entities.Income, "Gifts", "birthday", 4},
			{"Taxi", 2300, entities.Expense, "Transport", "airport", 2},
			{"Lunch", 1250, entities.Expense, "Food & Dining", "noodles", 1},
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
	categoryRepo := repositories.NewCategoryRepository(db)
	categorySvc := services.NewCategoryService(categoryRepo)
	transactionSvc := services.NewTransactionService(
		repositories.NewTransactionRepository(db),
		categoryRepo,
	)

	count := 0
	for _, u := range demoUsers {
		user, err := authSvc.Register(ctx, entities.Credentials{Email: u.email, Password: u.password})
		if err != nil {
			log.Fatalf("Failed to register %s: %v", u.email, err)
		}

		for _, c := range u.categories {
			if _, err := categorySvc.Create(ctx, user.ID, c.typ, c.name); err != nil {
				log.Fatalf("Failed to create category %q for %s: %v", c.name, u.email, err)
			}
		}

		for _, t := range u.transactions {
			category, err := categoryRepo.FindByName(ctx, user.ID, t.typ, t.category)
			if err != nil {
				log.Fatalf("Category %q not found for %s: %v", t.category, u.email, err)
			}

			created, err := transactionSvc.Create(ctx, user.ID, entities.Input{
				Title: t.title, Amount: t.amount, Type: t.typ, Note: t.note,
				CategoryID: category.ID,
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
