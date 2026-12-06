//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// checks a 401 response of the auth guard: status, message, and the WWW-Authenticate header
func assertUnauthorized(t *testing.T, rec *httptest.ResponseRecorder, message string) {
	t.Helper()
	assertError(t, rec, http.StatusUnauthorized, message)
	if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
		t.Errorf("WWW-Authenticate = %q, want %q", got, "Bearer")
	}
}

// GET /transactions with the given Authorization header ("" = no header)
func getTransactionsWithHeader(t *testing.T, header string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/transactions", nil)
	if header != "" {
		req.Header.Set("Authorization", header)
	}
	rec := httptest.NewRecorder()
	testHandler.ServeHTTP(rec, req)
	return rec
}

// TestAPI Guard: 12 frames

func TestAPI_Guard_NoHeaderOnEveryRoute(t *testing.T) { // T2 x Q1..Q6
	routes := []struct {
		name   string
		method string
		path   string
		body   any
	}{
		{"Q1_POST_transactions", http.MethodPost, "/transactions", sampleTransactionInput()},
		{"Q2_GET_transactions", http.MethodGet, "/transactions", nil},
		{"Q3_GET_transactions_id", http.MethodGet, "/transactions/1", nil},
		{"Q4_PUT_transactions_id", http.MethodPut, "/transactions/1", sampleTransactionInput()},
		{"Q5_DELETE_transactions_id", http.MethodDelete, "/transactions/1", nil},
		{"Q6_GET_summary", http.MethodGet, "/transactions/summary", nil},
	}
	for _, r := range routes {
		t.Run(r.name, func(t *testing.T) {
			resetTables(t)

			rec := do(t, testHandler, r.method, r.path, "", r.body)

			assertUnauthorized(t, rec, "missing or malformed Authorization header")
		})
	}
}

func TestAPI_Guard_BadHeaders(t *testing.T) { // T3..T8 on Q2
	resetTables(t)
	seedLoginUser(t, "user@example.com")
	expired := login(t, expiredTokenIssuer, "user@example.com").AccessToken
	otherSecret := login(t, otherSecretIssuer, "user@example.com").AccessToken
	refreshToken := login(t, testHandler, "user@example.com").RefreshToken

	cases := []struct {
		name    string
		header  string
		message string
	}{
		{"T3_OtherScheme", "Basic abc", "missing or malformed Authorization header"},
		{"T4_BearerWithoutToken", "Bearer", "missing or malformed Authorization header"},
		{"T5_NotAToken", "Bearer not.a.jwt", "invalid or expired token"},
		{"T6_ExpiredToken", "Bearer " + expired, "invalid or expired token"},
		{"T7_OtherSecret", "Bearer " + otherSecret, "invalid or expired token"},
		{"T8_RefreshTokenAsAccessToken", "Bearer " + refreshToken, "invalid or expired token"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := getTransactionsWithHeader(t, c.header)

			assertUnauthorized(t, rec, c.message)
		})
	}
}
