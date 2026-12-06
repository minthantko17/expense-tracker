package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"expense-tracker/internal/domain/entities"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type userRepository interface {
	Create(ctx context.Context, email, passwordHash string) (entities.User, error)
	GetByEmail(ctx context.Context, email string) (entities.User, error)
}

type refreshTokenRepository interface {
	Create(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error
	GetValid(ctx context.Context, tokenHash string) (entities.RefreshToken, error)
	Revoke(ctx context.Context, tokenHash string) (bool, error)
}

type AuthService struct {
	users         userRepository
	refreshTokens refreshTokenRepository
	jwtSecret     []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
	dummyHash     []byte // to compare when email is unknown

	now        func() time.Time // clock
	bcryptCost int              // bcrypt.DefaultCost in the real app, param is defined to control cost while testing
}

func NewAuthService(
	users userRepository,
	refreshTokens refreshTokenRepository,
	jwtSecret string,
	accessTTL, refreshTTL time.Duration,
) *AuthService {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("dummy-password"), bcrypt.DefaultCost) // hash password 2^CostTime
	return &AuthService{
		users:         users,
		refreshTokens: refreshTokens,
		jwtSecret:     []byte(jwtSecret),
		accessTTL:     accessTTL,
		refreshTTL:    refreshTTL,
		dummyHash:     dummy,
		now:           time.Now,
		bcryptCost:    bcrypt.DefaultCost,
	}
}

func (s *AuthService) Register(ctx context.Context, in entities.Credentials) (entities.User, error) {
	// validate credential
	email, err := validateCredentials(in)
	if err != nil {
		return entities.User{}, err
	}

	// hash password (return as []byte)
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), s.bcryptCost)
	if err != nil {
		return entities.User{}, err
	}
	return s.users.Create(ctx, email, string(hash))
}

func (s *AuthService) Login(ctx context.Context, in entities.Credentials) (entities.TokenPair, error) {
	email := normalizeEmail(in.Email)

	user, err := s.users.GetByEmail(ctx, email)
	if errors.Is(err, entities.ErrUserNotFound) {
		// intentionally compared with dummy to have the same response time (to hide if user account exist or not)
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(in.Password))
		return entities.TokenPair{}, entities.ErrInvalidCredentials
	}
	if err != nil {
		return entities.TokenPair{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(in.Password)); err != nil {
		return entities.TokenPair{}, entities.ErrInvalidCredentials
	}
	return s.issueTokens(ctx, user.ID)
}

func (s *AuthService) Refresh(ctx context.Context, rawToken string) (entities.TokenPair, error) {
	hash := hashToken(rawToken)

	// check if refresh token is valid
	rt, err := s.refreshTokens.GetValid(ctx, hash)
	if err != nil {
		return entities.TokenPair{}, err
	}

	ok, err := s.refreshTokens.Revoke(ctx, hash)
	if err != nil {
		return entities.TokenPair{}, err
	}
	if !ok {
		return entities.TokenPair{}, entities.ErrInvalidToken
	}
	return s.issueTokens(ctx, rt.UserID)
}

func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	_, err := s.refreshTokens.Revoke(ctx, hashToken(rawToken))
	return err
}

// Check signature and expiration, and return user ID
func (s *AuthService) ParseAccessToken(tokenStr string) (int64, error) {
	claims := &jwt.RegisteredClaims{}

	// decode and verify
	token, err := jwt.ParseWithClaims(
		tokenStr, // string to validate
		claims,   // where to store parsed claim (can later use e.g. claim.Subject)
		func(t *jwt.Token) (any, error) { return s.jwtSecret, nil }, // defiine which secret key to use for signature verification
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now), // library checks "exp" with the provided clock
	)
	if err != nil || !token.Valid {
		return 0, entities.ErrInvalidToken
	}

	id, err := strconv.ParseInt(claims.Subject, 10, 64) // string id -> int64 id
	if err != nil || id <= 0 {
		return 0, entities.ErrInvalidToken
	}
	return id, nil
}

// -- helpers--

// Generate both access and refresh token
func (s *AuthService) issueTokens(ctx context.Context, userID int64) (entities.TokenPair, error) {
	now := s.now().UTC()

	access, err := s.newAccessToken(userID, now)
	if err != nil {
		return entities.TokenPair{}, err
	}
	refresh, err := s.newRefreshToken(ctx, userID, now)
	if err != nil {
		return entities.TokenPair{}, err
	}

	return entities.TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int(s.accessTTL.Seconds()),
	}, nil
}

func (s *AuthService) newAccessToken(userID int64, now time.Time) (string, error) {
	claims := jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
}

// Makes a random token, stores its hash, and returns the raw token.
func (s *AuthService) newRefreshToken(ctx context.Context, userID int64, now time.Time) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)

	if err := s.refreshTokens.Create(ctx, userID, hashToken(token), now.Add(s.refreshTTL)); err != nil {
		return "", err
	}
	return token, nil
}

func validateCredentials(in entities.Credentials) (string, error) {
	email := normalizeEmail(in.Email)
	addr, err := mail.ParseAddress(email) //return *Address, err -- Address include Name, email

	// note: len() return as byte
	if err != nil || addr.Address != email || utf8.RuneCountInString(email) > 255 {
		return "", &entities.ValidationError{Message: "email is not valid"}
	}
	if !isVisibleASCII(in.Password) {
		return "", &entities.ValidationError{Message: "password may only contain English letters, numbers and symbols"}
	}
	if len(in.Password) < 8 {
		return "", &entities.ValidationError{Message: "password must be at least 8 characters"}
	}
	if len(in.Password) > 72 {
		return "", &entities.ValidationError{Message: "password must be at most 72 characters"}
	}
	return email, nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// Returns SHA-256 hex of token
func hashToken(token string) string {
	// token -> 32 byte -> hex
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])

	// token_slice := []byte(token)
	// sum := sha256.Sum256(token_slice) //32 byte array
	// sum_slice := sum[:]
	// return hex.EncodeToString(sum_slice)
}

// Accept visible ascii chars only: letters, digits and symbols (0x21 to 0x7E), no space.
// Ref: https://www.ascii-code.com/characters/printable-characters
func isVisibleASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7E {
			return false
		}
	}
	return true
}
