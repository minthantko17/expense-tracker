//go:build integration

package integration

import (
	"context"
	"errors"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/domain/repositories"
)

// TestUserRepo GetByID: 3 frames
func TestUserRepo_GetByID_ReturnsTheRightUser(t *testing.T) { // D1 x I1
	resetTables(t)
	seedUser(t, "first@example.com")
	wantID := seedUser(t, "wanted@example.com")
	seedUser(t, "last@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByID(context.Background(), wantID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != wantID {
		t.Errorf("ID = %d, want %d", got.ID, wantID)
	}
	if got.Email != "wanted@example.com" {
		t.Errorf("Email = %q, want %q", got.Email, "wanted@example.com")
	}
	if got.PasswordHash != "seed-hash" {
		t.Errorf("PasswordHash = %q, want %q", got.PasswordHash, "seed-hash")
	}
	if got.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero, want the time set by the database")
	}
}

func TestUserRepo_GetByID_UnknownID(t *testing.T) { // I2
	resetTables(t)
	seedUser(t, "first@example.com")
	lastID := seedUser(t, "last@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByID(context.Background(), lastID+1000) // nobody has this id

	if !errors.Is(err, entities.ErrUserNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrUserNotFound)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
}

func TestUserRepo_GetByID_ZeroID(t *testing.T) { // I3
	resetTables(t)
	seedUser(t, "first@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByID(context.Background(), 0)

	if !errors.Is(err, entities.ErrUserNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrUserNotFound)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
}

// TestUserRepo GetByEmail: 5 frames

func TestUserRepo_GetByEmail_OnlyWantedUserExists(t *testing.T) { // D2 x C1
	resetTables(t)
	wantID := seedUser(t, "user@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByEmail(context.Background(), "user@example.com")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != wantID {
		t.Errorf("ID = %d, want %d", got.ID, wantID)
	}
	if got.Email != "user@example.com" {
		t.Errorf("Email = %q, want %q", got.Email, "user@example.com")
	}
	if got.PasswordHash != "seed-hash" {
		t.Errorf("PasswordHash = %q, want %q", got.PasswordHash, "seed-hash")
	}
	if got.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero, want the time set by the database")
	}
}

func TestUserRepo_GetByEmail_ReturnsTheRightUserFromRepo(t *testing.T) { // D3
	resetTables(t)
	seedUser(t, "first@example.com")
	wantID := seedUser(t, "wanted@example.com")
	seedUser(t, "last@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByEmail(context.Background(), "wanted@example.com")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != wantID || got.Email != "wanted@example.com" {
		t.Errorf("got id %d, email %q; want id %d, email %q", got.ID, got.Email, wantID, "wanted@example.com")
	}
}

func TestUserRepo_GetByEmail_EmptyTable(t *testing.T) { // D1
	resetTables(t)
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByEmail(context.Background(), "user@example.com")

	if !errors.Is(err, entities.ErrUserNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrUserNotFound)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
}

func TestUserRepo_GetByEmail_OnlyOtherUsersExist(t *testing.T) { // D4
	resetTables(t)
	seedUser(t, "first@example.com")
	seedUser(t, "last@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByEmail(context.Background(), "wanted@example.com")

	if !errors.Is(err, entities.ErrUserNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrUserNotFound)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
}

func TestUserRepo_GetByEmail_IgnoresLetterCase(t *testing.T) { // C2
	resetTables(t)
	wantID := seedUser(t, "user@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.GetByEmail(context.Background(), "USER@Example.COM")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != wantID {
		t.Errorf("ID = %d, want %d", got.ID, wantID)
	}
	if got.Email != "user@example.com" { // the stored form, not the one in the query
		t.Errorf("Email = %q, want the stored %q", got.Email, "user@example.com")
	}
}

// TestUserRepo Create: TSL integration/user-repository 2.1 (5 frames)

func TestUserRepo_Create_SavesUser(t *testing.T) { // D1 x E1
	resetTables(t)
	repo := repositories.NewUserRepository(testDB)

	created, err := repo.Create(context.Background(), "new@example.com", "some-hash")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.ID <= 0 {
		t.Errorf("ID = %d, want greater than 0", created.ID)
	}
	if created.Email != "new@example.com" || created.PasswordHash != "some-hash" {
		t.Errorf("got email %q, hash %q; want %q, %q", created.Email, created.PasswordHash, "new@example.com", "some-hash")
	}
	if created.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero, want the time set by the database")
	}

	// check if created user is in the table
	stored, err := repo.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("GetByID after Create: %v", err)
	}
	if stored.ID != created.ID || stored.Email != created.Email || stored.PasswordHash != created.PasswordHash {
		t.Errorf("stored %+v, want %+v", stored, created)
	}
}

func TestUserRepo_Create_DuplicateEmail(t *testing.T) { // D2 x E2
	resetTables(t)
	existingID := seedUser(t, "user@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.Create(context.Background(), "user@example.com", "another-hash")

	if !errors.Is(err, entities.ErrEmailTaken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrEmailTaken)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
	assertOneUnchangedUser(t, repo, existingID)
}

func TestUserRepo_Create_DuplicateEmailWithOtherCase(t *testing.T) { // D2 x E3
	resetTables(t)
	existingID := seedUser(t, "user@example.com")
	repo := repositories.NewUserRepository(testDB)

	got, err := repo.Create(context.Background(), "USER@Example.COM", "another-hash")

	if !errors.Is(err, entities.ErrEmailTaken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrEmailTaken)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
	assertOneUnchangedUser(t, repo, existingID)
}

func TestUserRepo_Create_Email255Characters(t *testing.T) { // D1 x E4
	resetTables(t)
	repo := repositories.NewUserRepository(testDB)
	email := strings.Repeat("a", 243) + "@example.com" // 255 characters, the longest the column allows

	created, err := repo.Create(context.Background(), email, "some-hash")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.Email != email {
		t.Errorf("Email has %d characters, want the full %d", len(created.Email), len(email))
	}
}

func TestUserRepo_Create_Email256Characters(t *testing.T) { // D1 x E5
	resetTables(t)
	repo := repositories.NewUserRepository(testDB)
	email := strings.Repeat("a", 244) + "@example.com" // 256 characters, one too many

	got, err := repo.Create(context.Background(), email, "some-hash")

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if errors.Is(err, entities.ErrEmailTaken) {
		t.Errorf("a too-long email must not be reported as %v: %v", entities.ErrEmailTaken, err)
	}
	if got != (entities.User{}) {
		t.Errorf("got %+v, want an empty user", got)
	}
	if n := countUsers(t); n != 0 {
		t.Errorf("users table has %d rows, want 0", n)
	}
}

// Checks that a failed Create left the table as it was: exactly one user, still with the seeded hash
func assertOneUnchangedUser(t *testing.T, repo *repositories.UserRepository, id int64) {
	t.Helper()
	if n := countUsers(t); n != 1 {
		t.Errorf("users table has %d rows, want 1", n)
	}
	existing, err := repo.GetByID(context.Background(), id)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if existing.PasswordHash != "seed-hash" {
		t.Errorf("existing user's hash = %q, want it unchanged (%q)", existing.PasswordHash, "seed-hash")
	}
}
