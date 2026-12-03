package services

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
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
