package services

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// TestIsVisibleASCII: 8 frames.
func TestIsVisibleASCII(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{name: "V1 typical mix", in: "Passw0rd!", want: true},
		{name: "V2 empty string", in: "", want: true},
		{name: "V3 lowest allowed char ! (0x21)", in: "!", want: true},
		{name: "V4 highest allowed char ~ (0x7E)", in: "~", want: true},
		{name: "V5 contains a space (0x20)", in: "pass word", want: false},
		{name: "V6 contains a tab", in: "pass\tword", want: false},
		{name: "V7 contains DEL (0x7F)", in: "pass\x7Fword", want: false},
		{name: "V8 contains a multi-byte char", in: "pässword", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isVisibleASCII(tc.in); got != tc.want {
				t.Errorf("isVisibleASCII(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

// TestNormalizeEmail: 5 frames.
func TestNormalizeEmail(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "L1 x S1 already clean", in: "user@example.com", want: "user@example.com"},
		{name: "L2 x S1 upper case", in: "User@Example.COM", want: "user@example.com"},
		{name: "L1 x S2 spaces around", in: "  user@example.com  ", want: "user@example.com"},
		{name: "L2 x S2 upper case and spaces", in: "  User@Example.COM ", want: "user@example.com"},
		{name: "Z1 empty string", in: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := normalizeEmail(tc.in); got != tc.want {
				t.Errorf("normalizeEmail(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestHashToken covers TSL auth 2.3: 5 frames.
func TestHashToken_KnownValues(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string // SHA-256 as hex (known test vectors)
	}{
		{name: "K1 abc", in: "abc", want: "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"},
		{name: "K2 empty string", in: "", want: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := hashToken(tc.in); got != tc.want {
				t.Errorf("hashToken(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestHashToken_Format(t *testing.T) { // K3
	got := hashToken(strings.Repeat("x", 43)) // refresh token (base64.RawURLEncoding) has 43 chars.

	if len(got) != 64 {
		t.Errorf("length = %d, want 64", len(got))
	}
	if _, err := hex.DecodeString(got); err != nil {
		t.Errorf("not valid hex: %v", err)
	}
	if got != strings.ToLower(got) {
		t.Errorf("want lower-case hex, got %q", got)
	}
}

func TestHashToken_SameAndDifferentInputs(t *testing.T) {
	t.Run("P1 same token twice gives the same hash", func(t *testing.T) {
		first := hashToken("token-a")
		second := hashToken("token-a")
		if first != second {
			t.Errorf("same input gave different hashes: %q and %q", first, second)
		}
	})
	t.Run("P2 different tokens give different hashes", func(t *testing.T) {
		if hashToken("token-a") == hashToken("token-b") {
			t.Error("different inputs gave the same hash")
		}
	})
}

// TestValidateCredentials: 16 frames.
func TestValidateCredentials(t *testing.T) {
	const goodEmail = "user@example.com"
	const goodPassword = "my-password-123!"
	const msgEmail = "email is not valid"
	const msgCharset = "password may only contain English letters, numbers and symbols"
	const msgShort = "password must be at least 8 characters"
	const msgLong = "password must be at most 72 characters"

	tests := []struct {
		name      string
		in        entities.Credentials
		wantEmail string // expected normalized email
		wantErr   string
	}{
		// --- normal ---
		{
			name:      "E1 x P1 typical",
			in:        entities.Credentials{Email: goodEmail, Password: goodPassword},
			wantEmail: goodEmail,
		},

		// --- [single] ---
		{
			name:      "E2 email in upper case with spaces is normalized",
			in:        entities.Credentials{Email: "  User@Example.COM  ", Password: goodPassword},
			wantEmail: "user@example.com",
		},
		{
			name:      "E6 email exactly 255 characters",
			in:        entities.Credentials{Email: strings.Repeat("a", 243) + "@example.com", Password: goodPassword},
			wantEmail: strings.Repeat("a", 243) + "@example.com",
		},
		{
			name:      "P5 password exactly 8 characters",
			in:        entities.Credentials{Email: goodEmail, Password: "abcd1234"},
			wantEmail: goodEmail,
		},
		{
			name:      "P6 password exactly 72 characters",
			in:        entities.Credentials{Email: goodEmail, Password: strings.Repeat("a", 72)},
			wantEmail: goodEmail,
		},

		// --- [error]: email ---
		{
			name:    "E3 empty email",
			in:      entities.Credentials{Email: "", Password: goodPassword},
			wantErr: msgEmail,
		},
		{
			name:    "E4 email without @",
			in:      entities.Credentials{Email: "userexample.com", Password: goodPassword},
			wantErr: msgEmail,
		},
		{
			name:    "E5 email with a display name",
			in:      entities.Credentials{Email: "Bob <bob@example.com>", Password: goodPassword},
			wantErr: msgEmail,
		},
		{
			name:    "E7 email 256 characters",
			in:      entities.Credentials{Email: strings.Repeat("a", 244) + "@example.com", Password: goodPassword},
			wantErr: msgEmail,
		},

		// --- [error]: password ---
		{
			name:    "P2 password with a space",
			in:      entities.Credentials{Email: goodEmail, Password: "pass word123"},
			wantErr: msgCharset,
		},
		{
			name:    "P3 password with a non-English char",
			in:      entities.Credentials{Email: goodEmail, Password: "pässword123"},
			wantErr: msgCharset,
		},
		{
			name:    "P4 password 7 characters",
			in:      entities.Credentials{Email: goodEmail, Password: "abc1234"},
			wantErr: msgShort,
		},
		{
			name:    "P7 password 73 characters",
			in:      entities.Credentials{Email: goodEmail, Password: strings.Repeat("a", 73)},
			wantErr: msgLong,
		},
		{
			name:    "P8 empty password",
			in:      entities.Credentials{Email: goodEmail, Password: ""},
			wantErr: msgShort,
		},

		// --- [single][error]: several problems at once (the first rule wins) ---
		{
			name:    "X1 bad email and bad password",
			in:      entities.Credentials{Email: "not-an-email", Password: "short"},
			wantErr: msgEmail,
		},
		{
			name:    "X2 password with a space and only 7 characters",
			in:      entities.Credentials{Email: goodEmail, Password: "pass wo"},
			wantErr: msgCharset,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotEmail, err := validateCredentials(tc.in)

			if tc.wantErr != "" {
				var ve *entities.ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("expected a ValidationError, received %v", err)
				}
				if ve.Message != tc.wantErr {
					t.Errorf("error message = %q, want %q", ve.Message, tc.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotEmail != tc.wantEmail {
				t.Errorf("email = %q, want %q", gotEmail, tc.wantEmail)
			}
		})
	}
}

// TestRegister: 5 frames (I1 x R1 done here)
func TestRegister_SavesUserWithHashedPassword(t *testing.T) {
	saved := entities.User{ID: 1, Email: "user@example.com"}
	users := &fakeUserRepo{user: saved}
	svc := newTestAuthService(users, nil)

	got, err := svc.Register(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "my-password-123!"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != saved {
		t.Errorf("got %+v, want %+v", got, saved)
	}
	if users.gotEmail != "user@example.com" {
		t.Errorf("repository got email %q", users.gotEmail)
	}

	// the password must be stored as a bcrypt hash, never as plain text
	if users.gotHash == "my-password-123!" {
		t.Fatal("password was stored in plain text")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(users.gotHash), []byte("my-password-123!")); err != nil {
		t.Errorf("stored value is not a bcrypt hash of the password: %v", err)
	}
}

func TestRegister_ProvideRawEmailRepoGetNormalizedEmail(t *testing.T) { // I2
	users := &fakeUserRepo{}
	svc := newTestAuthService(users, nil)

	_, err := svc.Register(context.Background(),
		entities.Credentials{Email: "  User@Example.COM  ", Password: "my-password-123!"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if users.gotEmail != "user@example.com" {
		t.Errorf("repository got email %q, want %q", users.gotEmail, "user@example.com")
	}
}

func TestRegister_InvalidInputDoesNotCallRepo(t *testing.T) { // I3
	users := &fakeUserRepo{}
	svc := newTestAuthService(users, nil)

	_, err := svc.Register(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "short"})

	var ve *entities.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, received %v", err)
	}
	if users.calls != 0 {
		t.Errorf("repository was called %d times, want 0", users.calls)
	}
}

func TestRegister_EmailTaken(t *testing.T) { // R2
	users := &fakeUserRepo{err: entities.ErrEmailTaken}
	svc := newTestAuthService(users, nil)

	got, err := svc.Register(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "my-password-123!"})

	if !errors.Is(err, entities.ErrEmailTaken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrEmailTaken)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
}

func TestRegister_RepoErrorIsReturned(t *testing.T) { // R3
	mockError := errors.New("mock-db-error")
	users := &fakeUserRepo{err: mockError}
	svc := newTestAuthService(users, nil)

	got, err := svc.Register(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "my-password-123!"})

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
}

// TestLogin: 6 frames
func TestLogin_ValidCaseReturnsTokenPair(t *testing.T) { // U1 x W1 x M1 x T1
	user := newUserWithPassword(t, 5, "user@example.com", "my-password-123!")
	users := &fakeUserRepo{user: user}
	tokens := &fakeRefreshTokenRepo{}
	svc := newTestAuthService(users, tokens)

	pair, err := svc.Login(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "my-password-123!"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// access token: for user 5, and accepted by ParseAccessToken
	id, err := svc.ParseAccessToken(pair.AccessToken)
	if err != nil || id != 5 {
		t.Errorf("ParseAccessToken = %d, %v; want 5, nil", id, err)
	}
	if pair.ExpiresIn != 900 {
		t.Errorf("ExpiresIn = %d, want 900 (15 minutes)", pair.ExpiresIn)
	}

	// refresh token: 43 characters, and only its hash is stored
	if len(pair.RefreshToken) != 43 {
		t.Errorf("refresh token length = %d, want 43", len(pair.RefreshToken))
	}
	if tokens.gotTokenHash != hashToken(pair.RefreshToken) {
		t.Errorf("stored hash = %q, want the hash of the refresh token", tokens.gotTokenHash)
	}
	if tokens.gotUserID != 5 {
		t.Errorf("stored for user %d, want 5", tokens.gotUserID)
	}
	if want := testNow.Add(7 * 24 * time.Hour); !tokens.gotExpiresAt.Equal(want) {
		t.Errorf("expires_at = %v, want %v", tokens.gotExpiresAt, want)
	}
}

func TestLogin_NormalizesEmail(t *testing.T) { // M2
	user := newUserWithPassword(t, 5, "user@example.com", "my-password-123!")
	users := &fakeUserRepo{user: user}
	svc := newTestAuthService(users, &fakeRefreshTokenRepo{})

	_, err := svc.Login(context.Background(),
		entities.Credentials{Email: "  User@Example.COM ", Password: "my-password-123!"})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if users.gotLookupEmail != "user@example.com" {
		t.Errorf("repository was asked for %q, want %q", users.gotLookupEmail, "user@example.com")
	}
}

func TestLogin_UnknownEmail(t *testing.T) { // U2
	users := &fakeUserRepo{getErr: entities.ErrUserNotFound}
	tokens := &fakeRefreshTokenRepo{}
	svc := newTestAuthService(users, tokens)

	pair, err := svc.Login(context.Background(),
		entities.Credentials{Email: "nobody@example.com", Password: "my-password-123!"})

	if !errors.Is(err, entities.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want %v", err, entities.ErrInvalidCredentials)
	}
	if pair != (entities.TokenPair{}) {
		t.Errorf("got %+v, want an empty token pair", pair)
	}
	if tokens.createCalls != 0 {
		t.Errorf("a refresh token was created (%d times)", tokens.createCalls)
	}
}

func TestLogin_UserLookupFails(t *testing.T) { // U3
	mockError := errors.New("mock-db-error")
	users := &fakeUserRepo{getErr: mockError}
	svc := newTestAuthService(users, &fakeRefreshTokenRepo{})

	_, err := svc.Login(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "my-password-123!"})

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if errors.Is(err, entities.ErrInvalidCredentials) {
		t.Error("a database failure must not look like a wrong password")
	}
}

func TestLogin_WrongPassword(t *testing.T) { // W2
	user := newUserWithPassword(t, 5, "user@example.com", "my-password-123!")
	users := &fakeUserRepo{user: user}
	tokens := &fakeRefreshTokenRepo{}
	svc := newTestAuthService(users, tokens)

	pair, err := svc.Login(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "another-password-1"})

	if !errors.Is(err, entities.ErrInvalidCredentials) {
		t.Fatalf("error = %v, want %v", err, entities.ErrInvalidCredentials)
	}
	if pair != (entities.TokenPair{}) {
		t.Errorf("got %+v, want an empty token pair", pair)
	}
	if tokens.createCalls != 0 {
		t.Errorf("a refresh token was created (%d times)", tokens.createCalls)
	}
}

func TestLogin_SavingRefreshTokenFails(t *testing.T) { // T2
	mockError := errors.New("mock-db-error")
	user := newUserWithPassword(t, 5, "user@example.com", "my-password-123!")
	users := &fakeUserRepo{user: user}
	tokens := &fakeRefreshTokenRepo{createErr: mockError}
	svc := newTestAuthService(users, tokens)

	pair, err := svc.Login(context.Background(),
		entities.Credentials{Email: "user@example.com", Password: "my-password-123!"})

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if pair != (entities.TokenPair{}) {
		t.Errorf("got %+v, want an empty token pair", pair)
	}
}

// signs an access token the same way the service does, with the key you choose
func signToken(t *testing.T, key string, claims jwt.RegisteredClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// TestParseAccessToken: 3 frames
func TestParseAccessToken(t *testing.T) {
	const testSecret = "test-secret-at-least-32-characters-long" // same as newTestAuthService
	claims := jwt.RegisteredClaims{
		Subject:   "7",
		IssuedAt:  jwt.NewNumericDate(testNow),
		ExpiresAt: jwt.NewNumericDate(testNow.Add(15 * time.Minute)),
	}

	t.Run("A1 valid token", func(t *testing.T) {
		svc := newTestAuthService(&fakeUserRepo{}, nil)

		id, err := svc.ParseAccessToken(signToken(t, testSecret, claims))

		if err != nil || id != 7 {
			t.Errorf("got %d, %v; want 7, nil", id, err)
		}
	})

	t.Run("A2 expired token", func(t *testing.T) {
		svc := newTestAuthService(&fakeUserRepo{}, nil)
		svc.now = func() time.Time { return testNow.Add(16 * time.Minute) } // 1 minute after expiry

		_, err := svc.ParseAccessToken(signToken(t, testSecret, claims))

		if !errors.Is(err, entities.ErrInvalidToken) {
			t.Errorf("error = %v, want %v", err, entities.ErrInvalidToken)
		}
	})

	t.Run("A3 signed with a different secret", func(t *testing.T) {
		svc := newTestAuthService(&fakeUserRepo{}, nil)

		_, err := svc.ParseAccessToken(signToken(t, "a-different-secret-also-32-characters!", claims))

		if !errors.Is(err, entities.ErrInvalidToken) {
			t.Errorf("error = %v, want %v", err, entities.ErrInvalidToken)
		}
	})
}

// TestRefresh: 5 frames
func TestRefresh_ValidTokenRevoked(t *testing.T) { // G1 x V1
	tokens := &fakeRefreshTokenRepo{
		validToken: entities.RefreshToken{ID: 1, UserID: 5},
		revoked:    true,
	}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)
	const raw = "raw-refresh-token"

	pair, err := svc.Refresh(context.Background(), raw)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// the old token is looked up and revoked by its hash
	if tokens.getValidHash != hashToken(raw) || tokens.revokeHash != hashToken(raw) {
		t.Errorf("looked up %q and revoked %q, want both %q", tokens.getValidHash, tokens.revokeHash, hashToken(raw))
	}
	if tokens.revokeCalls != 1 {
		t.Errorf("revoke called %d times, want 1", tokens.revokeCalls)
	}
	// a NEW pair for the token's user
	if id, err := svc.ParseAccessToken(pair.AccessToken); err != nil || id != 5 {
		t.Errorf("ParseAccessToken = %d, %v; want 5, nil", id, err)
	}
	if pair.RefreshToken == raw || len(pair.RefreshToken) != 43 {
		t.Errorf("new refresh token %q is not a new 43-character token", pair.RefreshToken)
	}
	if tokens.createCalls != 1 || tokens.gotUserID != 5 || tokens.gotTokenHash != hashToken(pair.RefreshToken) {
		t.Errorf("new token not stored correctly: calls=%d user=%d hash=%q", tokens.createCalls, tokens.gotUserID, tokens.gotTokenHash)
	}
}

func TestRefresh_TokenNotValid(t *testing.T) { // G2
	tokens := &fakeRefreshTokenRepo{getValidErr: entities.ErrInvalidToken}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)

	pair, err := svc.Refresh(context.Background(), "raw-refresh-token")

	if !errors.Is(err, entities.ErrInvalidToken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrInvalidToken)
	}
	if pair != (entities.TokenPair{}) {
		t.Errorf("got %+v, want an empty token pair", pair)
	}
	if tokens.revokeCalls != 0 || tokens.createCalls != 0 {
		t.Errorf("revoke called %d times, create called %d times; want 0 and 0", tokens.revokeCalls, tokens.createCalls)
	}
}

func TestRefresh_LookupFails(t *testing.T) { // G3
	mockError := errors.New("mock-db-error")
	tokens := &fakeRefreshTokenRepo{getValidErr: mockError}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)

	_, err := svc.Refresh(context.Background(), "raw-refresh-token")

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if tokens.revokeCalls != 0 || tokens.createCalls != 0 {
		t.Errorf("revoke called %d times, create called %d times; want 0 and 0", tokens.revokeCalls, tokens.createCalls)
	}
}

func TestRefresh_NothingRevoked(t *testing.T) { // V2: someone used the token a moment earlier
	tokens := &fakeRefreshTokenRepo{
		validToken: entities.RefreshToken{ID: 1, UserID: 5},
		revoked:    false,
	}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)

	pair, err := svc.Refresh(context.Background(), "raw-refresh-token")

	if !errors.Is(err, entities.ErrInvalidToken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrInvalidToken)
	}
	if pair != (entities.TokenPair{}) {
		t.Errorf("got %+v, want an empty token pair", pair)
	}
	if tokens.createCalls != 0 {
		t.Errorf("a new token was created (%d times)", tokens.createCalls)
	}
}

func TestRefresh_RevokeFails(t *testing.T) { // V3
	mockError := errors.New("mock-db-error")
	tokens := &fakeRefreshTokenRepo{
		validToken: entities.RefreshToken{ID: 1, UserID: 5},
		revokeErr:  mockError,
	}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)

	_, err := svc.Refresh(context.Background(), "raw-refresh-token")

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if tokens.createCalls != 0 {
		t.Errorf("a new token was created (%d times)", tokens.createCalls)
	}
}

// TestLogout: 3 frames
func TestLogout_RevokesByHash(t *testing.T) { // V1
	tokens := &fakeRefreshTokenRepo{revoked: true}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)
	const raw = "raw-refresh-token"

	err := svc.Logout(context.Background(), raw)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tokens.revokeHash == raw {
		t.Error("the raw token was sent to the repository")
	}
	if tokens.revokeHash != hashToken(raw) {
		t.Errorf("revoked %q, want %q", tokens.revokeHash, hashToken(raw))
	}
}

func TestLogout_NothingToRevokeIsNotAnError(t *testing.T) { // V2
	tokens := &fakeRefreshTokenRepo{revoked: false}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)

	if err := svc.Logout(context.Background(), "raw-refresh-token"); err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestLogout_RepoErrorIsReturned(t *testing.T) { // V3
	mockError := errors.New("mock-db-error")
	tokens := &fakeRefreshTokenRepo{revokeErr: mockError}
	svc := newTestAuthService(&fakeUserRepo{}, tokens)

	err := svc.Logout(context.Background(), "raw-refresh-token")

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
}
