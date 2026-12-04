//go:build integration

package repositories

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"
)

// empty and reset tables before each integration test
func resetTables(t *testing.T) {
	t.Helper()
	for _, table := range []string{"refresh_tokens", "transactions", "users"} {
		if _, err := testDB.Exec("DELETE FROM " + table); err != nil {
			t.Fatalf("reset %s: %v", table, err)
		}
	}
}

// seed users for test db, and return id
func seedUser(t *testing.T, email string) int64 {
	t.Helper()
	res, err := testDB.Exec(`INSERT INTO users (email, password_hash) VALUES (?, ?)`, email, "seed-hash")
	if err != nil {
		t.Fatalf("seed user %q: %v", email, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("seed user %q: %v", email, err)
	}
	return id
}

// countUsers returns how many rows the users table has.
func countUsers(t *testing.T) int {
	t.Helper()
	var n int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		t.Fatalf("count users: %v", err)
	}
	return n
}

// tokenHash returns a 64-character fake token hash made of the given character
func tokenHash(c string) string {
	return strings.Repeat(c, 64)
}

// seedRefreshToken inserts a refresh token with plain SQL and returns its id.
// A revoked token gets a revoked_at 2 hours in the past.
func seedRefreshToken(t *testing.T, userID int64, hash string, expiresAt time.Time, revoked bool) int64 {
	t.Helper()
	var revokedAt any // nil is stored as NULL
	if revoked {
		revokedAt = time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	}
	res, err := testDB.Exec(
		`INSERT INTO refresh_tokens (user_id, token_hash, expires_at, revoked_at) VALUES (?, ?, ?, ?)`,
		userID, hash, expiresAt, revokedAt,
	)
	if err != nil {
		t.Fatalf("seed refresh token: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("seed refresh token: %v", err)
	}
	return id
}

// revokedAtOf reads revoked_at straight from the table (not valid = NULL = not revoked).
func revokedAtOf(t *testing.T, hash string) sql.NullTime {
	t.Helper()
	var at sql.NullTime
	if err := testDB.QueryRow(`SELECT revoked_at FROM refresh_tokens WHERE token_hash = ?`, hash).Scan(&at); err != nil {
		t.Fatalf("read revoked_at: %v", err)
	}
	return at
}

// countTokens returns how many rows the refresh_tokens table has.
func countTokens(t *testing.T) int {
	t.Helper()
	var n int
	if err := testDB.QueryRow(`SELECT COUNT(*) FROM refresh_tokens`).Scan(&n); err != nil {
		t.Fatalf("count refresh tokens: %v", err)
	}
	return n
}

// inOneHour and oneHourAgo are rounded to whole seconds, because the column stores whole seconds.
func inOneHour() time.Time  { return time.Now().UTC().Add(time.Hour).Truncate(time.Second) }
func oneHourAgo() time.Time { return time.Now().UTC().Add(-time.Hour).Truncate(time.Second) }

// Normal baseline valid transaction input. Fields can be changed as needed by tests.
func sampleTransactionInput() entities.Input {
	return entities.Input{Title: "Lunch", Amount: 1234, Type: entities.Expense, Note: "with team"}
}

// Rounded to whole seconds (since created_at stores whole seconds)
func hoursAgo(n int) time.Time {
	return time.Now().UTC().Add(-time.Duration(n) * time.Hour).Truncate(time.Second)
}

// Inserts a transaction with plain SQL and returns its id.
func seedTransaction(t *testing.T, userID int64, in entities.Input, createdAt time.Time) int64 {
	t.Helper()
	res, err := testDB.Exec(
		`INSERT INTO transactions (user_id, title, amount, type, note, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		userID, in.Title, in.Amount, in.Type, in.Note, createdAt,
	)
	if err != nil {
		t.Fatalf("seed transaction: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("seed transaction: %v", err)
	}
	return id
}

// Reads a row straight from the table (any owner), without the repository under test.
func storedTransaction(t *testing.T, id int64) entities.Transaction {
	t.Helper()
	var tx entities.Transaction
	err := testDB.QueryRow(
		`SELECT id, title, amount, type, note, created_at FROM transactions WHERE id = ?`, id,
	).Scan(&tx.ID, &tx.Title, &tx.Amount, &tx.Type, &tx.Note, &tx.CreatedAt)
	if err != nil {
		t.Fatalf("read transaction %d: %v", id, err)
	}
	return tx
}

// Returns how many transactions the user has (userID 0 = all users).
func countTransactions(t *testing.T, userID int64) int {
	t.Helper()
	query, args := `SELECT COUNT(*) FROM transactions`, []any{}
	if userID != 0 {
		query += ` WHERE user_id = ?`
		args = append(args, userID)
	}
	var n int
	if err := testDB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count transactions: %v", err)
	}
	return n
}
