//go:build integration

package integration

import (
	"net/http"
	"testing"

	"expense-tracker/internal/domain/entities"
)

// body of /auth/refresh and /auth/logout
func refreshBody(token string) map[string]string {
	return map[string]string{"refresh_token": token}
}

// TestAPI Register: 6 frames

func TestAPI_Register_NewUser(t *testing.T) { // E1 x P1
	resetTables(t)

	rec := do(t, testHandler, http.MethodPost, "/auth/register", "",
		entities.Credentials{Email: "new@example.com", Password: "password123"})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	body := decode[map[string]any](t, rec)
	if id, _ := body["id"].(float64); id <= 0 {
		t.Errorf("id = %v, want greater than 0", body["id"])
	}
	if body["email"] != "new@example.com" {
		t.Errorf("email = %v, want %q", body["email"], "new@example.com")
	}
	if _, ok := body["created_at"]; !ok {
		t.Error("created_at is missing")
	}
	for _, field := range []string{"password", "password_hash", "PasswordHash"} {
		if _, ok := body[field]; ok {
			t.Errorf("the response has a %q field, it must never be sent", field)
		}
	}
	login(t, testHandler, "new@example.com") // fails the test if the new user cannot log in
}

func TestAPI_Register_Refused(t *testing.T) {
	cases := []struct {
		name    string
		body    any
		status  int
		message string
	}{
		{"E2_EmailAlreadyRegistered", entities.Credentials{Email: "taken@example.com", Password: "password123"}, http.StatusConflict, "email already registered"},
		{"E3_SameEmailOtherCase", entities.Credentials{Email: "TAKEN@Example.COM", Password: "password123"}, http.StatusConflict, "email already registered"},
		{"E4_NotAnEmail", entities.Credentials{Email: "not-an-email", Password: "password123"}, http.StatusBadRequest, "email is not valid"},
		{"P2_PasswordTooShort", entities.Credentials{Email: "new@example.com", Password: "1234567"}, http.StatusBadRequest, "password must be at least 8 characters"},
		{"B1_NotJSON", "{{", http.StatusBadRequest, "invalid json body"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			seedLoginUser(t, "taken@example.com")

			rec := do(t, testHandler, http.MethodPost, "/auth/register", "", c.body)

			assertError(t, rec, c.status, c.message)
			if n := countUsers(t); n != 1 {
				t.Errorf("users table has %d rows, want 1 (no user added)", n)
			}
		})
	}
}

// TestAPI Login: 4 frames

func TestAPI_Login_Success(t *testing.T) {
	cases := []struct {
		name  string
		email string
	}{
		{"M1_RightCredentials", "user@example.com"},
		{"M4_CapitalLettersAndSpaces", "  USER@Example.COM  "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			seedLoginUser(t, "user@example.com")

			rec := do(t, testHandler, http.MethodPost, "/auth/login", "",
				entities.Credentials{Email: c.email, Password: testPassword})

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			pair := decode[entities.TokenPair](t, rec)
			if pair.AccessToken == "" || pair.RefreshToken == "" {
				t.Fatalf("got %+v, want both tokens set", pair)
			}
			rec = do(t, testHandler, http.MethodGet, "/transactions", pair.AccessToken, nil)
			if rec.Code != http.StatusOK {
				t.Errorf("the access token was refused: status %d", rec.Code)
			}
		})
	}
}

func TestAPI_Login_Refused(t *testing.T) {
	cases := []struct {
		name  string
		email string
		pass  string
	}{
		{"M2_WrongPassword", "user@example.com", "wrong-password"},
		{"M3_UnknownEmail", "nobody@example.com", testPassword},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			seedLoginUser(t, "user@example.com")

			rec := do(t, testHandler, http.MethodPost, "/auth/login", "",
				entities.Credentials{Email: c.email, Password: c.pass})

			assertError(t, rec, http.StatusUnauthorized, "invalid email or password") // same for both
		})
	}
}

// TestAPI Refresh: 4 frames

func TestAPI_Refresh_ValidToken(t *testing.T) { // R1
	resetTables(t)
	seedLoginUser(t, "user@example.com")
	old := login(t, testHandler, "user@example.com")

	rec := do(t, testHandler, http.MethodPost, "/auth/refresh", "", refreshBody(old.RefreshToken))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	pair := decode[entities.TokenPair](t, rec)
	if pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatalf("got %+v, want both tokens set", pair)
	}
	rec = do(t, testHandler, http.MethodGet, "/transactions", pair.AccessToken, nil)
	if rec.Code != http.StatusOK {
		t.Errorf("the new access token was refused: status %d", rec.Code)
	}
}

func TestAPI_Refresh_UsedTwice(t *testing.T) { // R2
	resetTables(t)
	seedLoginUser(t, "user@example.com")
	old := login(t, testHandler, "user@example.com")
	first := do(t, testHandler, http.MethodPost, "/auth/refresh", "", refreshBody(old.RefreshToken))
	if first.Code != http.StatusOK {
		t.Fatalf("first refresh: status %d, want %d", first.Code, http.StatusOK)
	}

	second := do(t, testHandler, http.MethodPost, "/auth/refresh", "", refreshBody(old.RefreshToken))

	assertError(t, second, http.StatusUnauthorized, "invalid or expired token")
}

func TestAPI_Refresh_Refused(t *testing.T) {
	cases := []struct {
		name string
		body any
	}{
		{"R3_NobodyIssuedIt", refreshBody("nobody-issued-this-token")},
		{"R4_FieldMissing", map[string]string{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)

			rec := do(t, testHandler, http.MethodPost, "/auth/refresh", "", c.body)

			assertError(t, rec, http.StatusUnauthorized, "invalid or expired token")
		})
	}
}

// TestAPI Logout: 3 frames

func TestAPI_Logout_ValidToken(t *testing.T) { // O1 x S1
	resetTables(t)
	seedLoginUser(t, "user@example.com")
	pair := login(t, testHandler, "user@example.com")

	rec := do(t, testHandler, http.MethodPost, "/auth/logout", "", refreshBody(pair.RefreshToken))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	rec = do(t, testHandler, http.MethodPost, "/auth/refresh", "", refreshBody(pair.RefreshToken))
	assertError(t, rec, http.StatusUnauthorized, "invalid or expired token")
}

func TestAPI_Logout_OtherSessionStaysValid(t *testing.T) { // O1 x S2
	resetTables(t)
	seedLoginUser(t, "user@example.com")
	first := login(t, testHandler, "user@example.com")
	second := login(t, testHandler, "user@example.com")

	rec := do(t, testHandler, http.MethodPost, "/auth/logout", "", refreshBody(first.RefreshToken))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: status %d, want %d", rec.Code, http.StatusNoContent)
	}

	rec = do(t, testHandler, http.MethodPost, "/auth/refresh", "", refreshBody(second.RefreshToken))
	if rec.Code != http.StatusOK {
		t.Errorf("the second session was stopped: status %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestAPI_Logout_UnknownToken(t *testing.T) { // O2
	resetTables(t)

	rec := do(t, testHandler, http.MethodPost, "/auth/logout", "", refreshBody("nobody-issued-this-token"))

	if rec.Code != http.StatusNoContent {
		t.Errorf("status = %d, want %d (body: %s)", rec.Code, http.StatusNoContent, rec.Body.String())
	}
}
