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
	amount   int64 // cents: 1250 = 12.50
	typ      entities.Type
	category string // name of a system category, or one of the user's custom ones
	note     string
	daysAgo  int
}

type demoCategory struct {
	typ     entities.Type
	name    string
	archive bool // delete it after its transactions are created: it is used, so it gets archived
}

type demoUser struct {
	email        string
	password     string
	categories   []demoCategory // custom categories, created before the transactions
	transactions []demoTransaction
}

var demoUsers = []demoUser{
	// alice has the most data: 37 transactions in about 3 months (2 pages of 20), to try paging, sorting,
	// the date range, the keyword search and the summary.
	// Words to search: taxi (3 notes, different cases), "50%" and "gift_" (wildcard characters),
	// cafe (finds "Café"), coffee (a note, and the custom category Coffee), gym (a note, and the category Gym).
	{"alice@example.com", "password123",
		[]demoCategory{
			{entities.Expense, "Coffee", false},
			{entities.Expense, "Gym", false},
			{entities.Expense, "Old Hobby", true}, // used, then archived
		},
		[]demoTransaction{
			// income
			{300000, entities.Income, "Salary", "December", 10},
			{300000, entities.Income, "Salary", "November", 40},
			{300000, entities.Income, "Salary", "October", 70},
			{75000, entities.Income, "Freelance", "logo design", 20},
			{20000, entities.Income, "Freelance", "poster design", 50},
			{2500, entities.Income, "Refunds", "gift_card refund", 12},
			{10000, entities.Income, "Gifts", "birthday", 33},
			{1500, entities.Income, "Investments", "dividend", 60},
			// housing and bills
			{120000, entities.Expense, "Housing & Rent", "December", 9},
			{120000, entities.Expense, "Housing & Rent", "November", 39},
			{120000, entities.Expense, "Housing & Rent", "October", 69},
			{5000, entities.Expense, "Utilities", "internet, monthly", 2},
			{5000, entities.Expense, "Utilities", "internet, monthly", 32},
			{5000, entities.Expense, "Utilities", "internet, monthly", 62},
			// groceries
			{8550, entities.Expense, "Groceries", "weekly shop", 5},
			{7200, entities.Expense, "Groceries", "weekly shop", 12},
			{9100, entities.Expense, "Groceries", "weekly shop", 19},
			{6400, entities.Expense, "Groceries", "coffee beans", 26},
			// transport (3 taxi notes in different cases, and two rows with the same amount on the same day)
			{2300, entities.Expense, "Transport", "Taxi to airport", 8},
			{900, entities.Expense, "Transport", "taxi", 14},
			{1800, entities.Expense, "Transport", "TAXI home late", 21},
			{3000, entities.Expense, "Transport", "bus pass", 28},
			{1200, entities.Expense, "Transport", "bus", 7},
			{1200, entities.Expense, "Food & Dining", "lunch", 7},
			// custom categories: Coffee rows mostly have no note (found by the category name only)
			{450, entities.Expense, "Coffee", "", 1},
			{480, entities.Expense, "Coffee", "Café latte", 3},
			{450, entities.Expense, "Coffee", "", 6},
			{500, entities.Expense, "Coffee", "", 9},
			{4500, entities.Expense, "Gym", "monthly pass", 4},
			{4500, entities.Expense, "Gym", "monthly pass", 34},
			{4500, entities.Expense, "Gym", "monthly pass", 64},
			{800, entities.Expense, "Gym", "gym session", 18},
			{2500, entities.Expense, "Old Hobby", "paint set", 55},
			// others
			{3999, entities.Expense, "Shopping", "50% discount", 11},
			{12000, entities.Expense, "Shopping", "winter jacket", 25},
			{3500, entities.Expense, "Health", "pharmacy", 16},
			{1800, entities.Expense, "Entertainment", "cinema", 22},
		}},
	{"bob@example.com", "password123", nil,
		[]demoTransaction{
			{250000, entities.Income, "Salary", "", 7},
			{3000, entities.Expense, "Transport", "bus pass", 4},
		}},
	// the example user of the Swagger docs
	{"me@example.com", "my-password-123!", nil,
		[]demoTransaction{
			{500000, entities.Income, "Salary", "December", 6},
			{10000, entities.Income, "Gifts", "birthday", 4},
			{2300, entities.Expense, "Transport", "airport", 2},
			{1250, entities.Expense, "Food & Dining", "noodles", 1},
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

			day := time.Now().UTC().AddDate(0, 0, -t.daysAgo) // the day the transaction belongs to

			created, err := transactionSvc.Create(ctx, user.ID, entities.Input{
				Amount: t.amount, Type: t.typ, Date: day.Format(entities.DateLayout), Note: t.note,
				CategoryID: category.ID,
			})
			if err != nil {
				log.Fatalf("Failed to create a %q transaction for %s: %v", t.category, u.email, err)
			}

			// the service sets created_at to now, so move it back to the same day to make the lists look real
			if _, err := db.ExecContext(ctx, `UPDATE transactions SET created_at = ? WHERE id = ?`, day, created.ID); err != nil {
				log.Fatalf("Failed to set the recording time of a %q transaction: %v", t.category, err)
			}
			count++
		}

		// a category that is used cannot be deleted for good, so this archives it
		for _, c := range u.categories {
			if !c.archive {
				continue
			}
			category, err := categoryRepo.FindByName(ctx, user.ID, c.typ, c.name)
			if err != nil {
				log.Fatalf("Category %q not found for %s: %v", c.name, u.email, err)
			}
			if _, err := categorySvc.Delete(ctx, user.ID, category.ID); err != nil {
				log.Fatalf("Failed to archive category %q for %s: %v", c.name, u.email, err)
			}
		}
	}
	log.Printf("Seeded %d users and %d transactions (logins are in cmd/seed/main.go)", len(demoUsers), count)
}
