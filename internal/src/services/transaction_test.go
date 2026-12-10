package services

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
)

// TestValidate covers TSL section 2.1 (test-spec/unit/transaction.tsl.md): 24 frames.
func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		in      entities.Input
		want    entities.Input // expected cleaned result (checked only when wantErr is "")
		wantErr string         // expected error message ("" = no error expected)
	}{
		// --- [error]: 9 frames ---
		{
			name:    "T1 empty title",
			in:      entities.Input{Title: "", Amount: 1250, Type: entities.Expense},
			wantErr: "title is required",
		},
		{
			name:    "T2 title with only spaces",
			in:      entities.Input{Title: "   ", Amount: 1250, Type: entities.Expense},
			wantErr: "title is required",
		},
		{
			name:    "T6 title 256 characters",
			in:      entities.Input{Title: strings.Repeat("a", 256), Amount: 1250, Type: entities.Expense},
			wantErr: "title must be at most 255 characters",
		},
		{
			name:    "A1 negative amount",
			in:      entities.Input{Title: "Lunch", Amount: -1250, Type: entities.Expense},
			wantErr: "amount must be greater than 0",
		},
		{
			name:    "A2 zero amount",
			in:      entities.Input{Title: "Lunch", Amount: 0, Type: entities.Expense},
			wantErr: "amount must be greater than 0",
		},
		{
			name:    "Y3 empty type",
			in:      entities.Input{Title: "Lunch", Amount: 1250, Type: ""},
			wantErr: "type must be 'income' or 'expense'",
		},
		{
			name:    "Y4 unknown type",
			in:      entities.Input{Title: "Lunch", Amount: 1250, Type: "transfer"},
			wantErr: "type must be 'income' or 'expense'",
		},
		{
			name:    "Y5 wrong case type",
			in:      entities.Input{Title: "Lunch", Amount: 1250, Type: "Income"},
			wantErr: "type must be 'income' or 'expense'",
		},
		{
			name:    "N4 note 256 characters",
			in:      entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, Note: strings.Repeat("a", 256)},
			wantErr: "note must be at most 255 characters",
		},

		// --- normal: 4 frames ---
		{
			name: "normal: income with note",
			in:   entities.Input{Title: "Salary", Amount: 1250, Type: entities.Income, Note: "monthly"},
			want: entities.Input{Title: "Salary", Amount: 1250, Type: entities.Income, Note: "monthly"},
		},
		{
			name: "normal: income without note",
			in:   entities.Input{Title: "Salary", Amount: 1250, Type: entities.Income},
			want: entities.Input{Title: "Salary", Amount: 1250, Type: entities.Income},
		},
		{
			name: "normal: expense with note",
			in:   entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, Note: "with friends"},
			want: entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, Note: "with friends"},
		},
		{
			name: "normal: expense without note",
			in:   entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense},
			want: entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense},
		},

		// --- [single]: 8 frames ---
		{
			name: "T3 title 1 character",
			in:   entities.Input{Title: "a", Amount: 1250, Type: entities.Expense},
			want: entities.Input{Title: "a", Amount: 1250, Type: entities.Expense},
		},
		{
			name: "T5 title exactly 255 characters",
			in:   entities.Input{Title: strings.Repeat("a", 255), Amount: 1250, Type: entities.Expense},
			want: entities.Input{Title: strings.Repeat("a", 255), Amount: 1250, Type: entities.Expense},
		},
		{
			name: "T7 title 255 multi-byte characters",
			in:   entities.Input{Title: strings.Repeat("あ", 255), Amount: 1250, Type: entities.Expense},
			want: entities.Input{Title: strings.Repeat("あ", 255), Amount: 1250, Type: entities.Expense},
		},
		{
			name: "T8 title with spaces around is trimmed",
			in:   entities.Input{Title: "  Lunch  ", Amount: 1250, Type: entities.Expense},
			want: entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense},
		},
		{
			name: "A3 smallest amount (1)",
			in:   entities.Input{Title: "Lunch", Amount: 1, Type: entities.Expense},
			want: entities.Input{Title: "Lunch", Amount: 1, Type: entities.Expense},
		},
		{
			name: "A5 largest amount (max int64)",
			in:   entities.Input{Title: "Lunch", Amount: math.MaxInt64, Type: entities.Expense},
			want: entities.Input{Title: "Lunch", Amount: math.MaxInt64, Type: entities.Expense},
		},
		{
			name: "N3 note exactly 255 characters",
			in:   entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, Note: strings.Repeat("a", 255)},
			want: entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, Note: strings.Repeat("a", 255)},
		},
		{
			name: "N5 note 255 characters with spaces around is trimmed and accepted",
			in:   entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, Note: "  " + strings.Repeat("a", 255) + "  "},
			want: entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, Note: strings.Repeat("a", 255)},
		},

		// --- [single][error]: 3 frames, several problems at once ---
		{
			name:    "X1 title empty + amount 0 + type unknown",
			in:      entities.Input{Title: "", Amount: 0, Type: "transfer"},
			wantErr: "title is required",
		},
		{
			name:    "X2 amount 0 + type unknown + note 256",
			in:      entities.Input{Title: "Lunch", Amount: 0, Type: "transfer", Note: strings.Repeat("a", 256)},
			wantErr: "amount must be greater than 0",
		},
		{
			name:    "X3 type unknown + note 256",
			in:      entities.Input{Title: "Lunch", Amount: 1250, Type: "transfer", Note: strings.Repeat("a", 256)},
			wantErr: "type must be 'income' or 'expense'",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validate(tc.in)

			if tc.wantErr != "" {
				var validationError *entities.ValidationError
				if !errors.As(err, &validationError) {
					t.Fatalf("expected a ValidationError, received %v", err)
				}
				if validationError.Message != tc.wantErr {
					t.Errorf("error message = %q, want %q", validationError.Message, tc.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// A valid input that uses the given category id
func validInput(categoryID int64) entities.Input {
	return entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense, CategoryID: categoryID}
}

// A category lookup that finds an active expense category with this id (accepts validInput(id))
func okCategory(id int64) *fakeCategoryGetter {
	return &fakeCategoryGetter{cat: activeCategory(id, entities.Expense)}
}

// TestCreate: 5 frames
func TestCreate_ReturnsSavedTransaction(t *testing.T) {
	saved := entities.Transaction{ID: 1, Title: "Lunch", Amount: 1250, Type: entities.Expense}
	repo := &fakeTransactionRepo{tx: saved}
	cats := okCategory(3)
	svc := NewTransactionService(repo, cats)

	got, err := svc.Create(context.Background(), 7, validInput(3))

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != saved {
		t.Errorf("got %+v, want %+v", got, saved)
	}
	if repo.calls != 1 {
		t.Errorf("repository called %d times, want 1", repo.calls)
	}
	if repo.gotUserID != 7 {
		t.Errorf("repository got userID %d, want 7", repo.gotUserID)
	}
	if repo.gotInput.CategoryID != 3 {
		t.Errorf("repository got category id %d, want 3", repo.gotInput.CategoryID)
	}
	if cats.calls != 1 || cats.gotUserID != 7 || cats.gotID != 3 {
		t.Errorf("category lookup: calls %d, userID %d, id %d; want 1, 7, 3", cats.calls, cats.gotUserID, cats.gotID)
	}
}

func TestCreate_TrimsTitleSavedInRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	svc := NewTransactionService(repo, okCategory(3))

	in := validInput(3)
	in.Title = "  Lunch  "
	_, err := svc.Create(context.Background(), 7, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotInput.Title != "Lunch" {
		t.Errorf("repository got %q, want %q", repo.gotInput.Title, "Lunch")
	}
}

func TestCreate_InvalidInputDoesNotCallRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	cats := okCategory(3)
	svc := NewTransactionService(repo, cats)

	in := validInput(3)
	in.Amount = 0 // 0 not allowed
	_, err := svc.Create(context.Background(), 7, in)

	var ve *entities.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, received %v", err)
	}
	if repo.calls != 0 {
		t.Errorf("repository was called %d times, want 0", repo.calls)
	}
	if cats.calls != 0 {
		t.Errorf("category lookup was called %d times, want 0", cats.calls)
	}
}

func TestCreate_RejectedCategoryDoesNotCallRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	cats := &fakeCategoryGetter{err: entities.ErrCategoryNotFound}
	svc := NewTransactionService(repo, cats)

	got, err := svc.Create(context.Background(), 7, validInput(3))

	if !errors.Is(err, entities.ErrCategoryNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
	if repo.calls != 0 {
		t.Errorf("repository was called %d times, want 0", repo.calls)
	}
}

func TestCreate_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo, okCategory(3))

	got, err := svc.Create(context.Background(), 7, validInput(3))

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

// The transaction as it is stored now: it already uses category 5
func storedTransaction() entities.Transaction {
	return entities.Transaction{ID: 2, Category: entities.CategoryRef{ID: 5}}
}

// TestUpdate: 8 frames
func TestUpdate_ReturnUpdatedTransaction(t *testing.T) {
	updated := entities.Transaction{ID: 2, Title: "Dinner", Amount: 1250, Type: entities.Expense}
	repo := &fakeTransactionRepo{tx: storedTransaction(), updated: updated}
	// The category is archived, but it is the one the transaction already has, so it is accepted.
	// This also proves Update passes the current category id to checkCategory.
	cats := &fakeCategoryGetter{cat: archivedCategory(5, entities.Expense)}
	svc := NewTransactionService(repo, cats)

	in := validInput(5)
	in.Title = "Dinner"
	got, err := svc.Update(context.Background(), 8, 2, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != updated {
		t.Errorf("got %+v, want %+v", got, updated)
	}
	if repo.gotUserID != 8 || repo.gotID != 2 {
		t.Errorf("repository got userID %d, id %d", repo.gotUserID, repo.gotID)
	}
	if repo.calls != 2 || repo.updateCalls != 1 {
		t.Errorf("repository calls: %d total, %d updates; want 2 (load, update), 1", repo.calls, repo.updateCalls)
	}
	if repo.gotInput.CategoryID != 5 {
		t.Errorf("repository got category id %d, want 5", repo.gotInput.CategoryID)
	}
	if cats.calls != 1 || cats.gotUserID != 8 || cats.gotID != 5 {
		t.Errorf("category lookup: calls %d, userID %d, id %d; want 1, 8, 5", cats.calls, cats.gotUserID, cats.gotID)
	}
}

func TestUpdate_TrimsTitleUpdatedInRepo(t *testing.T) {
	repo := &fakeTransactionRepo{tx: storedTransaction()}
	svc := NewTransactionService(repo, okCategory(5))

	in := validInput(5)
	in.Title = "  Lunch  "
	in.Note = "  Fried rice "
	_, err := svc.Update(context.Background(), 7, 2, in)

	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if repo.gotInput.Title != "Lunch" || repo.gotInput.Note != "Fried rice" {
		t.Errorf("repository got Title: %q, Note: %q, want %q, %q", repo.gotInput.Title, repo.gotInput.Note, "Lunch", "Fried rice")
	}
}

func TestUpdate_InvalidInputDoesNotCallRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	cats := okCategory(5)
	svc := NewTransactionService(repo, cats)

	in := validInput(5)
	in.Amount = 0 // 0 not allowed
	_, err := svc.Update(context.Background(), 7, 2, in)

	var ve *entities.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, received %v", err)
	}
	if repo.calls != 0 {
		t.Errorf("repository was called %d times, want 0", repo.calls)
	}
	if cats.calls != 0 {
		t.Errorf("category lookup was called %d times, want 0", cats.calls)
	}
}

// G2: loading the current transaction fails (any load error is returned unchanged)
func TestUpdate_LoadingCurrentFails(t *testing.T) {
	repo := &fakeTransactionRepo{err: entities.ErrNotFound}
	cats := okCategory(5)
	svc := NewTransactionService(repo, cats)

	got, err := svc.Update(context.Background(), 7, 2, validInput(5))

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
	if cats.calls != 0 {
		t.Errorf("category lookup was called %d times, want 0", cats.calls)
	}
	if repo.updateCalls != 0 {
		t.Errorf("update was called %d times, want 0", repo.updateCalls)
	}
}

func TestUpdate_RejectedCategoryDoesNotUpdate(t *testing.T) {
	repo := &fakeTransactionRepo{tx: storedTransaction()}
	cats := &fakeCategoryGetter{cat: archivedCategory(6, entities.Expense)}
	svc := NewTransactionService(repo, cats)

	got, err := svc.Update(context.Background(), 7, 2, validInput(6)) // switching 5 -> archived 6

	if !errors.Is(err, entities.ErrCategoryArchived) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryArchived)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
	if repo.updateCalls != 0 {
		t.Errorf("update was called %d times, want 0", repo.updateCalls)
	}
}

// U2 and U3: saving the update fails
func TestUpdate_SavingFails(t *testing.T) {
	mockError := errors.New("mock-db-error")
	tests := []struct {
		name string
		err  error
	}{
		{name: "U2 not found", err: entities.ErrNotFound},
		{name: "U3 other error", err: mockError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{tx: storedTransaction(), updateErr: tc.err}
			svc := NewTransactionService(repo, okCategory(5))

			got, err := svc.Update(context.Background(), 7, 2, validInput(5))

			if !errors.Is(err, tc.err) {
				t.Fatalf("error = %v, want %v", err, tc.err)
			}
			if got != (entities.Transaction{}) {
				t.Errorf("got %+v, want an empty transaction", got)
			}
		})
	}
}

// TestCheckCategory: 6 frames (TSL 2.8)
func TestCheckCategory(t *testing.T) {
	tests := []struct {
		name       string
		categoryID int64 // category_id of the input
		txType     entities.Type
		cat        entities.Category // what the lookup finds
		lookupErr  error             // what the lookup fails with
		current    int64             // currentCategoryID

		wantLookup     bool   // the lookup must be called
		wantValidation string // expected ValidationError message ("" = not a validation error)
		wantErr        error  // expected error (errors.Is)
	}{
		// --- [error] ---
		{name: "C1 category_id 0", categoryID: 0, txType: entities.Expense, wantValidation: "category_id is required"},
		{name: "K2 category lookup fails", categoryID: 3, txType: entities.Expense, lookupErr: entities.ErrCategoryNotFound,
			wantLookup: true, wantErr: entities.ErrCategoryNotFound},
		{name: "Y2 x K1 type mismatch", categoryID: 3, txType: entities.Income, cat: activeCategory(3, entities.Expense),
			wantLookup: true, wantValidation: "category type must match transaction type"},
		{name: "K3 x P2 archived, switching to it", categoryID: 3, txType: entities.Expense, cat: archivedCategory(3, entities.Expense),
			current: 9, wantLookup: true, wantErr: entities.ErrCategoryArchived},

		// --- normal and [single] ---
		{name: "normal: active, same type, new transaction", categoryID: 3, txType: entities.Expense, cat: activeCategory(3, entities.Expense),
			wantLookup: true},
		{name: "K3 x P3 keeping the archived category is allowed", categoryID: 3, txType: entities.Expense, cat: archivedCategory(3, entities.Expense),
			current: 3, wantLookup: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cats := &fakeCategoryGetter{cat: tc.cat, err: tc.lookupErr}
			svc := NewTransactionService(&fakeTransactionRepo{}, cats)
			in := entities.Input{Type: tc.txType, CategoryID: tc.categoryID}

			err := svc.checkCategory(context.Background(), 7, in, tc.current)

			switch {
			case tc.wantValidation != "":
				var ve *entities.ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("expected a ValidationError, received %v", err)
				}
				if ve.Message != tc.wantValidation {
					t.Errorf("error message = %q, want %q", ve.Message, tc.wantValidation)
				}
			case tc.wantErr != nil:
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
			default:
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}

			if tc.wantLookup {
				if cats.calls != 1 || cats.gotUserID != 7 || cats.gotID != tc.categoryID {
					t.Errorf("category lookup: calls %d, userID %d, id %d; want 1, 7, %d", cats.calls, cats.gotUserID, cats.gotID, tc.categoryID)
				}
			} else if cats.calls != 0 {
				t.Errorf("category lookup was called %d times, want 0", cats.calls)
			}
		})
	}
}

// TestList: 8 frames
func TestList_PassesFilterAndReturnsItems(t *testing.T) {
	salary := entities.Transaction{ID: 1, Title: "Salary", Amount: 5000, Type: entities.Income}
	lunch := entities.Transaction{ID: 2, Title: "Lunch", Amount: 1250, Type: entities.Expense}

	tests := []struct {
		name      string
		filter    entities.ListFilter
		repoItems []entities.Transaction // what the repository returns for this filter
	}{
		{name: "F1 no filter", filter: entities.ListFilter{}, repoItems: []entities.Transaction{salary, lunch}},
		{name: "F2 filter income", filter: entities.ListFilter{Type: entities.Income}, repoItems: []entities.Transaction{salary}},
		{name: "F3 filter expense", filter: entities.ListFilter{Type: entities.Expense}, repoItems: []entities.Transaction{lunch}},
		{name: "F6 category filter only", filter: entities.ListFilter{CategoryID: 5}, repoItems: []entities.Transaction{lunch}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{txs: tc.repoItems}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			got, err := svc.List(context.Background(), 7, tc.filter)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got, tc.repoItems) {
				t.Errorf("got %+v, want %+v", got, tc.repoItems)
			}
			if repo.gotFilter != tc.filter {
				t.Errorf("repository got filter %+v, want %+v", repo.gotFilter, tc.filter)
			}
			if repo.gotUserID != 7 {
				t.Errorf("repository got userID %d, want 7", repo.gotUserID)
			}
		})
	}
}

func TestList_ReturnEmpyListWhenRepoEmpty(t *testing.T) {
	repo := &fakeTransactionRepo{} // returns no items
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	got, err := svc.List(context.Background(), 7, entities.ListFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("got %d items, want 0", len(got))
	}
}

func TestList_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	got, err := svc.List(context.Background(), 7, entities.ListFilter{})

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if got != nil {
		t.Errorf("got %+v, want nil", got)
	}
}

func TestList_InvalidFilterDoesNotCallRepo(t *testing.T) {
	tests := []struct {
		name   string
		filter entities.ListFilter
	}{
		{name: "F4 unknown type", filter: entities.ListFilter{Type: "transfer"}},
		{name: "F5 wrong case type", filter: entities.ListFilter{Type: "Income"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			_, err := svc.List(context.Background(), 7, tc.filter)

			var ve *entities.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected a ValidationError, received %v", err)
			}
			if ve.Message != "type must be 'income' or 'expense'" {
				t.Errorf("error message = %q", ve.Message)
			}
			if repo.calls != 0 {
				t.Errorf("repository was called %d times, want 0", repo.calls)
			}
		})
	}
}

// TestGetByID: 3 frames
func TestGetByID_ReturnsTransaction(t *testing.T) {
	found := entities.Transaction{ID: 3, Title: "Lunch", Amount: 1250, Type: entities.Expense}
	repo := &fakeTransactionRepo{tx: found}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	got, err := svc.GetByID(context.Background(), 7, 3)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != found {
		t.Errorf("got %+v, want %+v", got, found)
	}
	if repo.gotUserID != 7 || repo.gotID != 3 {
		t.Errorf("repository got userID %d, id %d; want 7, 3", repo.gotUserID, repo.gotID)
	}
}

func TestGetByID_NotFound(t *testing.T) {
	repo := &fakeTransactionRepo{err: entities.ErrNotFound}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	got, err := svc.GetByID(context.Background(), 7, 3)

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

func TestGetByID_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	got, err := svc.GetByID(context.Background(), 7, 3)

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

// TestDelete: 3 frames
func TestDelete_Succeeds(t *testing.T) {
	repo := &fakeTransactionRepo{}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	err := svc.Delete(context.Background(), 7, 3)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotUserID != 7 || repo.gotID != 3 {
		t.Errorf("repository got userID %d, id %d; want 7, 3", repo.gotUserID, repo.gotID)
	}
}

func TestDelete_NotFound(t *testing.T) {
	repo := &fakeTransactionRepo{err: entities.ErrNotFound}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	err := svc.Delete(context.Background(), 7, 3)

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
}

func TestDelete_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	err := svc.Delete(context.Background(), 7, 3)

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
}

// TestSummary: 8 frames
func TestSummary_CalculatesBalance(t *testing.T) {
	tests := []struct {
		name        string
		income      int64
		expense     int64
		repoBalance int64 // the balance the repository (wrongly) sends back
		wantBalance int64
	}{
		{name: "I1 x E1 no data", income: 0, expense: 0, wantBalance: 0},
		{name: "I1 x E4 expense only", income: 0, expense: 2500, wantBalance: -2500},
		{name: "I2 x E1 income only", income: 5000, expense: 0, wantBalance: 5000},
		{name: "I2 x E2 expense less than income", income: 5000, expense: 1250, wantBalance: 3750},
		{name: "I2 x E3 expense equals income", income: 1000, expense: 1000, wantBalance: 0},
		{name: "I2 x E4 expense more than income", income: 1000, expense: 2500, wantBalance: -1500},
		{name: "B2 balance from repository is ignored", income: 5000, expense: 1250, repoBalance: 999, wantBalance: 3750},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{summary: entities.Summary{
				TotalIncome:  tc.income,
				TotalExpense: tc.expense,
				Balance:      tc.repoBalance,
			}}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			got, err := svc.Summary(context.Background(), 7)

			want := entities.Summary{TotalIncome: tc.income, TotalExpense: tc.expense, Balance: tc.wantBalance}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
			if repo.gotUserID != 7 {
				t.Errorf("repository got userID %d, want 7", repo.gotUserID)
			}
		})
	}
}

func TestSummary_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	got, err := svc.Summary(context.Background(), 7)

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	emptySummary := entities.Summary{}
	if got != emptySummary {
		t.Errorf("got %+v, want an empty summary", got)
	}
}
