//go:build integration

package repositories

import "testing"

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
