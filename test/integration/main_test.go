//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"expense-tracker/internal/app"
	"expense-tracker/internal/configuration"
	"expense-tracker/internal/domain/entities"

	_ "github.com/go-sql-driver/mysql" // registers "mysql" driver for sql.Open
	"github.com/testcontainers/testcontainers-go"
	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"
)

// tcmysql is an alias because repo already import MySQL driver as "mysql"

// shared db for every integration test
var testDB *sql.DB

var (
	testHandler        http.Handler // app under test
	otherSecretIssuer  http.Handler // same app with another jwt
	expiredTokenIssuer http.Handler // same secret, but access token expired
)

const (
	testSecret   = "test-secret-test-secret-test-secret-123"
	testPassword = "password123"
)

// ids of the built-in "Other" categories (created by migration 005). Tests use them as the default category.
var otherIncomeID, otherExpenseID int64

func loadOtherCategories(ctx context.Context) error {
	rows, err := testDB.QueryContext(ctx, `SELECT id, type FROM categories WHERE user_id IS NULL AND name = 'Other'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var typ entities.Type
		if err := rows.Scan(&id, &typ); err != nil {
			return err
		}
		if typ == entities.Income {
			otherIncomeID = id
		} else {
			otherExpenseID = id
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if otherIncomeID == 0 || otherExpenseID == 0 {
		return errors.New(`the built-in "Other" categories are missing`)
	}
	return nil
}

func newHandler(secret string, accessTTL time.Duration) http.Handler {
	return app.NewHandler(testDB, configuration.Config{
		JWTSecret:       secret,
		AccessTokenTTL:  accessTTL,
		RefreshTokenTTL: 24 * time.Hour,
	})
}

func TestMain(m *testing.M) {
	os.Exit(run(m)) //os.Exit does not defer func, so run() does
}

func run(m *testing.M) int {
	ctx := context.Background()

	// db creation & migration scripts
	scripts, err := filepath.Glob("../../migrations/*.up.sql")
	if err != nil || len(scripts) == 0 {
		log.Printf("cannot find the migration files: %v", err)
		return 1
	}

	// create db container and run scripts
	container, err := tcmysql.Run(ctx, "mysql:8.4",
		tcmysql.WithDatabase("expense_tracker_test"),
		tcmysql.WithUsername("tracker"),
		tcmysql.WithPassword("tracker_pass"),
		tcmysql.WithScripts(scripts...),
	)
	defer testcontainers.TerminateContainer(container) // remove container
	if err != nil {
		log.Printf("cannot start MYSQL (is Docker Running?): %v", err)
		return 1
	}

	// NOTE: same parameters as configuration.DSN() (need to keep them in sync)
	dsn, err := container.ConnectionString(ctx, "parseTime=true", "time_zone=%27%2B00%3A00%27")
	if err != nil {
		log.Printf("cannot get the connection string: %v", err)
		return 1
	}

	// open test db
	testDB, err = sql.Open("mysql", dsn)
	if err != nil {
		log.Printf("cannot open the database: %v", err)
		return 1
	}
	defer testDB.Close()

	if err := testDB.PingContext(ctx); err != nil {
		log.Printf("cannot reach the database: %v", err)
		return 1
	}

	if err := loadOtherCategories(ctx); err != nil {
		log.Printf("cannot load the built-in categories: %v", err)
		return 1
	}

	testHandler = newHandler(testSecret, 15*time.Minute)
	otherSecretIssuer = newHandler("another-secret-another-secret-12345", 15*time.Minute)
	expiredTokenIssuer = newHandler(testSecret, -time.Minute)

	return m.Run()
}
