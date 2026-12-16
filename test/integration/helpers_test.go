//go:build integration

package integration

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"

	"golang.org/x/crypto/bcrypt"
)

// ----- API Request Helpers -----

// one password hash for every seeded user, made once with the cheapest cost (fast).
var seedPasswordHash = func() string {
	h, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		panic(err)
	}
	return string(h)
}()

// Inserts a user who can log in with testPassword, and returns the id.
func seedLoginUser(t *testing.T, email string) int64 {
	t.Helper()
	res, err := testDB.Exec(`INSERT INTO users (email, password_hash) VALUES (?, ?)`, email, seedPasswordHash)
	if err != nil {
		t.Fatalf("seed login user %q: %v", email, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("seed login user %q: %v", email, err)
	}
	return id
}

// Sends one request to the handler and returns the recorded response.
// token "" = no Authorization header.
// body: nil = no body, a string = sent as it is (for bad JSON), anything else = encoded as JSON.
func do(t *testing.T, h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		reader = strings.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatalf("encode request body: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, reader)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// Reads the JSON body of a response into a T
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("response is not the expected JSON: %v\nbody: %s", err, rec.Body.String())
	}
	return v
}

// Calls POST /auth/login on the given app and returns the token pair
func login(t *testing.T, h http.Handler, email string) entities.TokenPair {
	t.Helper()
	rec := do(t, h, http.MethodPost, "/auth/login", "", entities.Credentials{Email: email, Password: testPassword})
	if rec.Code != http.StatusOK {
		t.Fatalf("login %q: status %d, body %s", email, rec.Code, rec.Body.String())
	}
	return decode[entities.TokenPair](t, rec)
}

// Returns a valid access token for the user (made by testHandler)
func loginToken(t *testing.T, email string) string {
	t.Helper()
	return login(t, testHandler, email).AccessToken
}

// Checks the status and the {"error": "..."} body of an error response
func assertError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantMessage string) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Errorf("status = %d, want %d (body: %s)", rec.Code, wantStatus, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want %q", ct, "application/json")
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body is not JSON: %v\nbody: %s", err, rec.Body.String())
	}
	if body["error"] != wantMessage {
		t.Errorf("error message = %q, want %q", body["error"], wantMessage)
	}
}

// ----- Repository-Database Helpers -----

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

// Normal baseline valid transaction input (an expense in the built-in "Other" category).
// Fields can be changed as needed by tests.
func sampleTransactionInput() entities.Input {
	return entities.Input{Amount: 1234, Type: entities.Expense, Date: "2026-03-15", Note: "with team", CategoryID: otherExpenseID}
}

// The id of the built-in "Other" category of this type
func otherCategoryID(typ entities.Type) int64 {
	if typ == entities.Income {
		return otherIncomeID
	}
	return otherExpenseID
}

// Returns the input with another type, and the built-in "Other" category of that type (so they match)
func withType(in entities.Input, typ entities.Type) entities.Input {
	in.Type, in.CategoryID = typ, otherCategoryID(typ)
	return in
}

// Inserts a category with plain SQL and returns its id.
// userID 0 = a system category (no owner). archived = already archived.
func seedCategory(t *testing.T, userID int64, typ entities.Type, name string, archived bool) int64 {
	t.Helper()
	var owner, archivedAt any // nil is stored as NULL
	if userID != 0 {
		owner = userID
	}
	if archived {
		archivedAt = time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	}
	res, err := testDB.Exec(
		`INSERT INTO categories (user_id, type, name, archived_at) VALUES (?, ?, ?, ?)`,
		owner, typ, name, archivedAt,
	)
	if err != nil {
		t.Fatalf("seed category %q: %v", name, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatalf("seed category %q: %v", name, err)
	}
	return id
}

// Rounded to whole seconds (since created_at stores whole seconds)
func hoursAgo(n int) time.Time {
	return time.Now().UTC().Add(-time.Duration(n) * time.Hour).Truncate(time.Second)
}

// Inserts a transaction with plain SQL and returns its id.
// The category is in.CategoryID, or the built-in "Other" of the input's type when it is 0.
// The date is in.Date, or the day of createdAt when it is empty.
func seedTransaction(t *testing.T, userID int64, in entities.Input, createdAt time.Time) int64 {
	t.Helper()
	categoryID := in.CategoryID
	if categoryID == 0 {
		categoryID = otherCategoryID(in.Type)
	}
	date := in.Date
	if date == "" {
		date = createdAt.Format(entities.DateLayout)
	}
	res, err := testDB.Exec(
		`INSERT INTO transactions (user_id, category_id, amount, type, `+"`date`"+`, note, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		userID, categoryID, in.Amount, in.Type, date, in.Note, createdAt,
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
// It includes the category, read with its own join.
func storedTransaction(t *testing.T, id int64) entities.Transaction {
	t.Helper()
	var tx entities.Transaction
	err := testDB.QueryRow(
		`SELECT t.id, t.amount, t.type, DATE_FORMAT(t.date, '%Y-%m-%d'), t.note, t.created_at, c.id, c.name, c.archived_at IS NOT NULL
		FROM transactions t JOIN categories c ON c.id = t.category_id WHERE t.id = ?`, id,
	).Scan(&tx.ID, &tx.Amount, &tx.Type, &tx.Date, &tx.Note, &tx.CreatedAt,
		&tx.Category.ID, &tx.Category.Name, &tx.Category.IsArchived)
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

// Reads a category straight from the table (any owner), without the repository under test.
func storedCategory(t *testing.T, id int64) entities.Category {
	t.Helper()
	var c entities.Category
	err := testDB.QueryRow(
		`SELECT id, user_id, type, name, archived_at, created_at FROM categories WHERE id = ?`, id,
	).Scan(&c.ID, &c.UserID, &c.Type, &c.Name, &c.ArchivedAt, &c.CreatedAt)
	if err != nil {
		t.Fatalf("read category %d: %v", id, err)
	}
	return c
}

// Counts the custom (owned) categories of the user (userID 0 = of all users).
func countCustomCategories(t *testing.T, userID int64) int {
	t.Helper()
	query, args := `SELECT COUNT(*) FROM categories WHERE user_id IS NOT NULL`, []any{}
	if userID != 0 {
		query = `SELECT COUNT(*) FROM categories WHERE user_id = ?`
		args = append(args, userID)
	}
	var n int
	if err := testDB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count categories: %v", err)
	}
	return n
}

// Counts the system categories (no owner), optionally of one type ("" = both).
func countSystemCategories(t *testing.T, typ entities.Type) int {
	t.Helper()
	query, args := `SELECT COUNT(*) FROM categories WHERE user_id IS NULL`, []any{}
	if typ != "" {
		query += ` AND type = ?`
		args = append(args, typ)
	}
	var n int
	if err := testDB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("count system categories: %v", err)
	}
	return n
}

// Two categories are the same when all their values are equal (the pointers are compared by value, not by address).
func sameCategory(a, b entities.Category) bool {
	sameOwner := (a.UserID == nil) == (b.UserID == nil) && (a.UserID == nil || *a.UserID == *b.UserID)
	sameArchive := (a.ArchivedAt == nil) == (b.ArchivedAt == nil) && (a.ArchivedAt == nil || a.ArchivedAt.Equal(*b.ArchivedAt))
	return a.ID == b.ID && a.Type == b.Type && a.Name == b.Name && sameOwner && sameArchive && a.CreatedAt.Equal(b.CreatedAt)
}
