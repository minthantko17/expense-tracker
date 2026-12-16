//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"expense-tracker/internal/domain/entities"
)

// TestAPI Other routes: TSL integration/api 2.12 (3 frames)

func TestAPI_Health(t *testing.T) { // H1
	rec := do(t, testHandler, http.MethodGet, "/health", "", nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := decode[map[string]string](t, rec); got["status"] != "ok" {
		t.Errorf("got %v, want status ok", got)
	}
}

func TestAPI_UnknownRoute(t *testing.T) { // H2
	rec := do(t, testHandler, http.MethodGet, "/no-such-route", "", nil)

	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestAPI_MethodNotAllowed(t *testing.T) { // H3
	rec := do(t, testHandler, http.MethodPut, "/transactions", "", nil)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

// TestAPI Flow: TSL integration/api 2.13 (1 frame)

func TestAPI_FullFlow(t *testing.T) { // W1
	resetTables(t)
	h := testHandler
	creds := func(email string) map[string]string {
		return map[string]string{"email": email, "password": "password123"}
	}
	mustStatus := func(step string, rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if got := rec.Code; got != want {
			t.Fatalf("%s: status = %d, want %d", step, got, want)
		}
	}

	// user A: register, log in, create, list
	mustStatus("register A", do(t, h, http.MethodPost, "/auth/register", "", creds("a@example.com")), http.StatusCreated)
	pair := login(t, h, "a@example.com")
	rec := do(t, h, http.MethodPost, "/transactions", pair.AccessToken, sampleTransactionInput())
	mustStatus("create", rec, http.StatusCreated)
	txID := decode[entities.Transaction](t, rec).ID
	rec = do(t, h, http.MethodGet, "/transactions", pair.AccessToken, nil)
	mustStatus("list", rec, http.StatusOK)
	if got := decode[entities.Page[entities.Transaction]](t, rec).Items; len(got) != 1 {
		t.Fatalf("list has %d transactions, want 1", len(got))
	}

	// refresh: the old refresh token stops working, the new access token works
	rec = do(t, h, http.MethodPost, "/auth/refresh", "", refreshBody(pair.RefreshToken))
	mustStatus("refresh", rec, http.StatusOK)
	newPair := decode[entities.TokenPair](t, rec)
	mustStatus("refresh with the old token", do(t, h, http.MethodPost, "/auth/refresh", "", refreshBody(pair.RefreshToken)), http.StatusUnauthorized)
	mustStatus("list with the new access token", do(t, h, http.MethodGet, "/transactions", newPair.AccessToken, nil), http.StatusOK)

	// logout: the refresh token stops working
	mustStatus("logout", do(t, h, http.MethodPost, "/auth/logout", "", refreshBody(newPair.RefreshToken)), http.StatusNoContent)
	mustStatus("refresh after logout", do(t, h, http.MethodPost, "/auth/refresh", "", refreshBody(newPair.RefreshToken)), http.StatusUnauthorized)

	// user B cannot reach A's transaction
	mustStatus("register B", do(t, h, http.MethodPost, "/auth/register", "", creds("b@example.com")), http.StatusCreated)
	b := login(t, h, "b@example.com").AccessToken
	mustStatus("B gets A's transaction", do(t, h, http.MethodGet, idPath(txID), b, nil), http.StatusNotFound)
	mustStatus("B updates A's transaction", do(t, h, http.MethodPut, idPath(txID), b, sampleTransactionInput()), http.StatusNotFound)
	mustStatus("B deletes A's transaction", do(t, h, http.MethodDelete, idPath(txID), b, nil), http.StatusNotFound)
	rec = do(t, h, http.MethodGet, "/transactions", b, nil)
	if got := decode[entities.Page[entities.Transaction]](t, rec).Items; len(got) != 0 {
		t.Errorf("B sees %d transactions, want 0", len(got))
	}
	if n := countTransactions(t, 0); n != 1 {
		t.Errorf("transactions table has %d rows, want 1 (A's is untouched)", n)
	}
}
