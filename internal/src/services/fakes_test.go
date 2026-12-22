package services

import (
	"context"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"

	"golang.org/x/crypto/bcrypt"
)

// --- Fake Transaction Repository ---
type fakeTransactionRepo struct {
	transactionRepository

	tx        entities.Transaction // what to return on success (single)
	err       error
	calls     int
	gotID     int64
	gotUserID int64
	gotInput  entities.Input

	// Update does two repository calls (GetByID, then Update), so its result has its own fields.
	// GetByID returns tx and err. Update returns updated and updateErr.
	updated     entities.Transaction
	updateErr   error
	updateCalls int

	txs       []entities.Transaction // what List returns on success
	total     int                    // the total List returns (all rows that match)
	summary   entities.Summary       // what Summary returns on success
	gotFilter entities.ListFilter

	gotSummaryFilter entities.SummaryFilter

	// Export: Count and Stream have their own fields, so a test can see each call
	exportCount     int                    // what Count returns on success
	countErr        error                  // makes Count fail
	streamRows      []entities.Transaction // what Stream gives to yield
	streamErr       error                  // makes Stream fail
	countCalls      int
	streamCalls     int
	gotCountFilter  entities.ExportFilter
	gotStreamFilter entities.ExportFilter
	gotStreamLimit  int
}

func (f *fakeTransactionRepo) Count(ctx context.Context, userID int64, filter entities.ExportFilter) (int, error) {
	f.countCalls++
	f.gotUserID = userID
	f.gotCountFilter = filter
	return f.exportCount, f.countErr
}

func (f *fakeTransactionRepo) Stream(
	ctx context.Context,
	userID int64,
	filter entities.ExportFilter,
	limit int,
	yield func(entities.Transaction) error,
) error {
	f.streamCalls++
	f.gotUserID = userID
	f.gotStreamFilter = filter
	f.gotStreamLimit = limit
	for _, t := range f.streamRows {
		if err := yield(t); err != nil {
			return err
		}
	}
	return f.streamErr
}

func (f *fakeTransactionRepo) Create(ctx context.Context, userID int64, in entities.Input) (entities.Transaction, error) {
	f.calls++
	f.gotUserID = userID
	f.gotInput = in
	return f.tx, f.err
}

func (f *fakeTransactionRepo) Update(ctx context.Context, userID int64, id int64, in entities.Input) (entities.Transaction, error) {
	f.calls++
	f.updateCalls++
	f.gotID = id
	f.gotUserID = userID
	f.gotInput = in
	return f.updated, f.updateErr
}

func (f *fakeTransactionRepo) List(ctx context.Context, userID int64, filter entities.ListFilter) ([]entities.Transaction, int, error) {
	f.calls++
	f.gotUserID = userID
	f.gotFilter = filter
	return f.txs, f.total, f.err
}

func (f *fakeTransactionRepo) GetByID(ctx context.Context, userID int64, id int64) (entities.Transaction, error) {
	f.calls++
	f.gotUserID = userID
	f.gotID = id
	return f.tx, f.err
}

func (f *fakeTransactionRepo) Delete(ctx context.Context, userID int64, id int64) error {
	f.calls++
	f.gotUserID = userID
	f.gotID = id
	return f.err
}

func (f *fakeTransactionRepo) Summary(ctx context.Context, userID int64, filter entities.SummaryFilter) (entities.Summary, error) {
	f.calls++
	f.gotUserID = userID
	f.gotSummaryFilter = filter
	return f.summary, f.err
}

// --- Fake category lookup (what the transaction service uses to check a category) ---
type fakeCategoryGetter struct {
	cat entities.Category // what to return on success
	err error

	calls     int
	gotUserID int64
	gotID     int64
}

func (f *fakeCategoryGetter) GetByID(ctx context.Context, userID, id int64) (entities.Category, error) {
	f.calls++
	f.gotUserID = userID
	f.gotID = id
	return f.cat, f.err
}

// An active category of the given type
func activeCategory(id int64, typ entities.Type) entities.Category {
	return entities.Category{ID: id, Type: typ}
}

// An archived category of the given type
func archivedCategory(id int64, typ entities.Type) entities.Category {
	at := testNow.Add(-time.Hour)
	return entities.Category{ID: id, Type: typ, ArchivedAt: &at}
}

// --- Fake Category Repository (what CategoryService uses) ---
type fakeCategoryRepo struct {
	categoryRepository

	// what each method returns
	list       []entities.Category
	listErr    error
	cat        entities.Category // GetByID
	getErr     error
	found      entities.Category // FindByName
	findErr    error
	count      int // CountActive
	countErr   error
	created    entities.Category
	createErr  error
	renamed    entities.Category
	renameErr  error
	deleteErr  error
	archiveErr error
	restored   entities.Category
	restoreErr error

	// what it received (the last call)
	calls              []string // the methods that were called, in order
	gotUserID          int64
	gotID              int64
	gotType            entities.Type // List, Create
	gotName            string        // Create, Rename
	gotIncludeArchived bool
	gotFindType        entities.Type
	gotFindName        string
}

// A repository that finds no category by name, unless a test says otherwise
func newCategoryRepo() *fakeCategoryRepo {
	return &fakeCategoryRepo{findErr: entities.ErrCategoryNotFound}
}

// How many times a method was called
func (f *fakeCategoryRepo) callCount(method string) int {
	n := 0
	for _, c := range f.calls {
		if c == method {
			n++
		}
	}
	return n
}

func (f *fakeCategoryRepo) List(ctx context.Context, userID int64, typ entities.Type, includeArchived bool) ([]entities.Category, error) {
	f.calls = append(f.calls, "List")
	f.gotUserID = userID
	f.gotType = typ
	f.gotIncludeArchived = includeArchived
	return f.list, f.listErr
}

func (f *fakeCategoryRepo) GetByID(ctx context.Context, userID, id int64) (entities.Category, error) {
	f.calls = append(f.calls, "GetByID")
	f.gotUserID = userID
	f.gotID = id
	return f.cat, f.getErr
}

func (f *fakeCategoryRepo) FindByName(ctx context.Context, userID int64, typ entities.Type, name string) (entities.Category, error) {
	f.calls = append(f.calls, "FindByName")
	f.gotUserID = userID
	f.gotFindType = typ
	f.gotFindName = name
	return f.found, f.findErr
}

func (f *fakeCategoryRepo) CountActive(ctx context.Context, userID int64) (int, error) {
	f.calls = append(f.calls, "CountActive")
	f.gotUserID = userID
	return f.count, f.countErr
}

func (f *fakeCategoryRepo) Create(ctx context.Context, userID int64, typ entities.Type, name string) (entities.Category, error) {
	f.calls = append(f.calls, "Create")
	f.gotUserID = userID
	f.gotType = typ
	f.gotName = name
	return f.created, f.createErr
}

func (f *fakeCategoryRepo) Rename(ctx context.Context, userID, id int64, name string) (entities.Category, error) {
	f.calls = append(f.calls, "Rename")
	f.gotUserID = userID
	f.gotID = id
	f.gotName = name
	return f.renamed, f.renameErr
}

func (f *fakeCategoryRepo) Delete(ctx context.Context, userID, id int64) error {
	f.calls = append(f.calls, "Delete")
	f.gotUserID = userID
	f.gotID = id
	return f.deleteErr
}

func (f *fakeCategoryRepo) Archive(ctx context.Context, userID, id int64) error {
	f.calls = append(f.calls, "Archive")
	f.gotUserID = userID
	f.gotID = id
	return f.archiveErr
}

func (f *fakeCategoryRepo) Restore(ctx context.Context, userID, id int64) (entities.Category, error) {
	f.calls = append(f.calls, "Restore")
	f.gotUserID = userID
	f.gotID = id
	return f.restored, f.restoreErr
}

// --- Fake User Repository ---
type fakeUserRepo struct {
	userRepository

	user   entities.User // what Create and GetByEmail return on success
	err    error         // makes Create fail
	getErr error         // makes GetByEmail fail

	calls          int
	gotEmail       string
	gotHash        string
	gotLookupEmail string
}

func (f *fakeUserRepo) Create(ctx context.Context, email, passwordHash string) (entities.User, error) {
	f.calls++
	f.gotEmail = email
	f.gotHash = passwordHash
	return f.user, f.err
}

func (f *fakeUserRepo) GetByEmail(ctx context.Context, email string) (entities.User, error) {
	f.gotLookupEmail = email
	return f.user, f.getErr
}

// to create mock user with a password hash
func newUserWithPassword(t *testing.T, id int64, email, password string) entities.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return entities.User{ID: id, Email: email, PasswordHash: string(hash)}
}

// --- Fake Refresh Token Repository ---
type fakeRefreshTokenRepo struct {
	refreshTokenRepository

	validToken  entities.RefreshToken // GetValid returns this on success
	getValidErr error
	revoked     bool // what Revoke returns on success (false = nothing was revoked)
	revokeErr   error
	createErr   error

	createCalls  int
	gotUserID    int64
	gotTokenHash string
	gotExpiresAt time.Time
	getValidHash string
	revokeCalls  int
	revokeHash   string
}

func (f *fakeRefreshTokenRepo) Create(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error {
	f.createCalls++
	f.gotUserID = userID
	f.gotTokenHash = tokenHash
	f.gotExpiresAt = expiresAt
	return f.createErr
}

func (f *fakeRefreshTokenRepo) GetValid(ctx context.Context, tokenHash string) (entities.RefreshToken, error) {
	f.getValidHash = tokenHash
	return f.validToken, f.getValidErr
}

func (f *fakeRefreshTokenRepo) Revoke(ctx context.Context, tokenHash string) (bool, error) {
	f.revokeCalls++
	f.revokeHash = tokenHash
	return f.revoked, f.revokeErr
}

// --- Auth service builder ---

// a fixed clock for tests
var testNow = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

func newTestAuthService(users userRepository, tokens refreshTokenRepository) *AuthService {
	dummy, _ := bcrypt.GenerateFromPassword([]byte("dummy"), bcrypt.MinCost)
	return &AuthService{
		users:         users,
		refreshTokens: tokens,
		jwtSecret:     []byte("test-secret-at-least-32-characters-long"),
		accessTTL:     15 * time.Minute,
		refreshTTL:    7 * 24 * time.Hour,
		dummyHash:     dummy,
		now:           func() time.Time { return testNow },
		bcryptCost:    bcrypt.MinCost,
	}
}
