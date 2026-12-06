//go:build integration

package integration

import (
	"context"
	"errors"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/domain/repositories"
)

// TestRefreshTokenRepo GetValid: 5 frames
func TestRefreshTokenRepo_GetValid_ReturnsValidToken(t *testing.T) { // T1 x O1
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	expiresAt := inOneHour()
	tokenID := seedRefreshToken(t, userID, tokenHash("a"), expiresAt, false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	got, err := repo.GetValid(context.Background(), tokenHash("a"))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != tokenID {
		t.Errorf("ID = %d, want %d", got.ID, tokenID)
	}
	if got.UserID != userID {
		t.Errorf("UserID = %d, want %d", got.UserID, userID)
	}
	if !got.ExpiresAt.Equal(expiresAt) {
		t.Errorf("ExpiresAt = %v, want %v", got.ExpiresAt, expiresAt)
	}
}

func TestRefreshTokenRepo_GetValid_ReturnsTheRightTokenWithRepoHavingOtherTokens(t *testing.T) { // T1 x O2
	resetTables(t)
	otherUser1 := seedUser(t, "other1@example.com")
	owner := seedUser(t, "owner@example.com")
	otherUser2 := seedUser(t, "other2@example.com")
	seedRefreshToken(t, otherUser1, tokenHash("b"), inOneHour(), false)
	wantID := seedRefreshToken(t, owner, tokenHash("a"), inOneHour(), false)
	seedRefreshToken(t, otherUser2, tokenHash("c"), inOneHour(), false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	got, err := repo.GetValid(context.Background(), tokenHash("a"))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != wantID || got.UserID != owner {
		t.Errorf("got id %d, user %d; want id %d, user %d", got.ID, got.UserID, wantID, owner)
	}
}

func TestRefreshTokenRepo_GetValid_UnknownHash(t *testing.T) { // T2
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	seedRefreshToken(t, userID, tokenHash("a"), inOneHour(), false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	got, err := repo.GetValid(context.Background(), tokenHash("b"))

	if !errors.Is(err, entities.ErrInvalidToken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrInvalidToken)
	}
	if got != (entities.RefreshToken{}) {
		t.Errorf("got %+v, want an empty token", got)
	}
}

func TestRefreshTokenRepo_GetValid_RevokedToken(t *testing.T) { // T3
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	seedRefreshToken(t, userID, tokenHash("a"), inOneHour(), true) // revoked
	repo := repositories.NewRefreshTokenRepository(testDB)

	got, err := repo.GetValid(context.Background(), tokenHash("a"))

	if !errors.Is(err, entities.ErrInvalidToken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrInvalidToken)
	}
	if got != (entities.RefreshToken{}) {
		t.Errorf("got %+v, want an empty token", got)
	}
}

func TestRefreshTokenRepo_GetValid_ExpiredToken(t *testing.T) { // T4
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	seedRefreshToken(t, userID, tokenHash("a"), oneHourAgo(), false) // not revoked, but expired
	repo := repositories.NewRefreshTokenRepository(testDB)

	got, err := repo.GetValid(context.Background(), tokenHash("a"))

	if !errors.Is(err, entities.ErrInvalidToken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrInvalidToken)
	}
	if got != (entities.RefreshToken{}) {
		t.Errorf("got %+v, want an empty token", got)
	}
}

// TestRefreshTokenRepo Revoke: 5 frames

func TestRefreshTokenRepo_Revoke_ActiveToken(t *testing.T) { // R1 x O1
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	seedRefreshToken(t, userID, tokenHash("a"), inOneHour(), false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	revoked, err := repo.Revoke(context.Background(), tokenHash("a"))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !revoked {
		t.Error("revoked = false, want true")
	}
	if _, err := repo.GetValid(context.Background(), tokenHash("a")); !errors.Is(err, entities.ErrInvalidToken) {
		t.Errorf("GetValid after Revoke: error = %v, want %v", err, entities.ErrInvalidToken)
	}
}

func TestRefreshTokenRepo_Revoke_LeavesOtherTokensValid(t *testing.T) { // R1 x O2
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	seedRefreshToken(t, userID, tokenHash("a"), inOneHour(), false)
	seedRefreshToken(t, userID, tokenHash("b"), inOneHour(), false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	revoked, err := repo.Revoke(context.Background(), tokenHash("a"))

	if err != nil || !revoked {
		t.Fatalf("Revoke = %v, %v; want true, nil", revoked, err)
	}
	if _, err := repo.GetValid(context.Background(), tokenHash("b")); err != nil {
		t.Errorf("the other token should still be valid, got error: %v", err)
	}
}

func TestRefreshTokenRepo_Revoke_AlreadyRevoked(t *testing.T) { // R2
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	seedRefreshToken(t, userID, tokenHash("a"), inOneHour(), true)
	before := revokedAtOf(t, tokenHash("a"))
	repo := repositories.NewRefreshTokenRepository(testDB)

	revoked, err := repo.Revoke(context.Background(), tokenHash("a"))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if revoked {
		t.Error("revoked = true, want false (it was revoked before)")
	}
	after := revokedAtOf(t, tokenHash("a"))
	if !after.Valid || !after.Time.Equal(before.Time) {
		t.Errorf("revoked_at changed from %v to %v, want the first revoke time kept", before, after)
	}
}

func TestRefreshTokenRepo_Revoke_UnknownHash(t *testing.T) { // R3
	resetTables(t)
	repo := repositories.NewRefreshTokenRepository(testDB)

	revoked, err := repo.Revoke(context.Background(), tokenHash("a"))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if revoked {
		t.Error("revoked = true, want false (there is no such token)")
	}
}

func TestRefreshTokenRepo_Revoke_ExpiredToken(t *testing.T) { // R4
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	seedRefreshToken(t, userID, tokenHash("a"), oneHourAgo(), false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	revoked, err := repo.Revoke(context.Background(), tokenHash("a"))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !revoked {
		t.Error("revoked = false, want true (an expired token can still be revoked)")
	}
}

// TestRefreshTokenRepo Create: 3 frames

func TestRefreshTokenRepo_Create_SavesToken(t *testing.T) { // U1 x H1
	resetTables(t)
	userID := seedUser(t, "user@example.com")
	expiresAt := inOneHour()
	repo := repositories.NewRefreshTokenRepository(testDB)

	err := repo.Create(context.Background(), userID, tokenHash("a"), expiresAt)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := repo.GetValid(context.Background(), tokenHash("a"))
	if err != nil {
		t.Fatalf("GetValid after Create: %v", err)
	}
	if got.UserID != userID {
		t.Errorf("UserID = %d, want %d", got.UserID, userID)
	}
	if !got.ExpiresAt.Equal(expiresAt) {
		t.Errorf("ExpiresAt = %v, want %v", got.ExpiresAt, expiresAt)
	}
}

func TestRefreshTokenRepo_Create_UnknownUser(t *testing.T) { // U2
	resetTables(t)
	existing := seedUser(t, "user@example.com")
	repo := repositories.NewRefreshTokenRepository(testDB)

	err := repo.Create(context.Background(), existing+1000, tokenHash("a"), inOneHour()) // unexisting userId

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if n := countTokens(t); n != 0 {
		t.Errorf("refresh_tokens has %d rows, want 0", n)
	}
}

func TestRefreshTokenRepo_Create_DuplicateHash(t *testing.T) { // H2
	resetTables(t)
	owner := seedUser(t, "owner@example.com")
	other := seedUser(t, "other@example.com")
	originalExpiry := inOneHour()
	seedRefreshToken(t, owner, tokenHash("a"), originalExpiry, false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	err := repo.Create(context.Background(), other, tokenHash("a"), inOneHour().Add(time.Hour))

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if n := countTokens(t); n != 1 {
		t.Errorf("refresh_tokens has %d rows, want 1", n)
	}
	got, err := repo.GetValid(context.Background(), tokenHash("a"))
	if err != nil {
		t.Fatalf("GetValid: %v", err)
	}
	if got.UserID != owner || !got.ExpiresAt.Equal(originalExpiry) {
		t.Errorf("existing token changed: user %d, expires %v; want user %d, expires %v", got.UserID, got.ExpiresAt, owner, originalExpiry)
	}
}

// Schema rule: 1 frame

func TestRefreshTokenRepo_DeletingUserDeletesTheirTokens(t *testing.T) { // X1
	resetTables(t)
	leaving := seedUser(t, "leaving@example.com")
	staying := seedUser(t, "staying@example.com")
	seedRefreshToken(t, leaving, tokenHash("a"), inOneHour(), false)
	seedRefreshToken(t, leaving, tokenHash("b"), inOneHour(), false)
	seedRefreshToken(t, staying, tokenHash("c"), inOneHour(), false)
	repo := repositories.NewRefreshTokenRepository(testDB)

	if _, err := testDB.Exec(`DELETE FROM users WHERE id = ?`, leaving); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	for _, hash := range []string{tokenHash("a"), tokenHash("b")} {
		if _, err := repo.GetValid(context.Background(), hash); !errors.Is(err, entities.ErrInvalidToken) {
			t.Errorf("token of the deleted user: error = %v, want %v", err, entities.ErrInvalidToken)
		}
	}
	if _, err := repo.GetValid(context.Background(), tokenHash("c")); err != nil {
		t.Errorf("token of the other user should still be valid, got error: %v", err)
	}
	if n := countTokens(t); n != 1 {
		t.Errorf("refresh_tokens has %d rows, want 1", n)
	}
}
