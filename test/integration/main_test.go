//go:build integration

package integration

import (
	"context"
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/go-sql-driver/mysql" // registers "mysql" driver for sql.Open
	"github.com/testcontainers/testcontainers-go"
	tcmysql "github.com/testcontainers/testcontainers-go/modules/mysql"
)

// tcmysql is an alias because repo already import MySQL driver as "mysql"

// shared db for every integration test
var testDB *sql.DB

// run once, around all integration test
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

	dsn, err := container.ConnectionString(ctx, "parseTime=true") // parseTime=true turn MySQL time into GO time.Time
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

	return m.Run()
}
