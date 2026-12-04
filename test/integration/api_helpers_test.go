//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"

	"golang.org/x/crypto/bcrypt"
)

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
