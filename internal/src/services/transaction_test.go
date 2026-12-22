package services

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
)

// A valid day, used by the frames that are not about the date
const testDate = "2026-03-15"

// TestValidate covers TSL section 2.1 (test-spec/unit/transaction.tsl.md): 23 frames.
func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		in      entities.Input
		want    entities.Input // expected cleaned result (checked only when wantErr is "")
		wantErr string         // expected error message ("" = no error expected)
	}{
		// --- [error]: 6 frames ---
		{
			name:    "A1 negative amount",
			in:      entities.Input{Amount: -1250, Date: testDate, Type: entities.Expense},
			wantErr: "amount must be greater than 0",
		},
		{
			name:    "A2 zero amount",
			in:      entities.Input{Amount: 0, Date: testDate, Type: entities.Expense},
			wantErr: "amount must be greater than 0",
		},
		{
			name:    "Y3 empty type",
			in:      entities.Input{Amount: 1250, Date: testDate, Type: ""},
			wantErr: "type must be 'income' or 'expense'",
		},
		{
			name:    "Y4 unknown type",
			in:      entities.Input{Amount: 1250, Date: testDate, Type: "transfer"},
			wantErr: "type must be 'income' or 'expense'",
		},
		{
			name:    "Y5 wrong case type",
			in:      entities.Input{Amount: 1250, Date: testDate, Type: "Income"},
			wantErr: "type must be 'income' or 'expense'",
		},
		{
			name:    "N4 note 256 characters",
			in:      entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense, Note: strings.Repeat("a", 256)},
			wantErr: "note must be at most 255 characters",
		},

		// --- normal: 4 frames ---
		{
			name: "normal: income with note",
			in:   entities.Input{Amount: 1250, Date: testDate, Type: entities.Income, Note: "monthly"},
			want: entities.Input{Amount: 1250, Date: testDate, Type: entities.Income, Note: "monthly"},
		},
		{
			name: "normal: income without note",
			in:   entities.Input{Amount: 1250, Date: testDate, Type: entities.Income},
			want: entities.Input{Amount: 1250, Date: testDate, Type: entities.Income},
		},
		{
			name: "normal: expense with note",
			in:   entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense, Note: "with friends"},
			want: entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense, Note: "with friends"},
		},
		{
			name: "normal: expense without note",
			in:   entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense},
			want: entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense},
		},

		// --- [single]: 4 frames ---
		{
			name: "A3 smallest amount (1)",
			in:   entities.Input{Amount: 1, Date: testDate, Type: entities.Expense},
			want: entities.Input{Amount: 1, Date: testDate, Type: entities.Expense},
		},
		{
			name: "A5 largest amount (max int64)",
			in:   entities.Input{Amount: math.MaxInt64, Date: testDate, Type: entities.Expense},
			want: entities.Input{Amount: math.MaxInt64, Date: testDate, Type: entities.Expense},
		},
		{
			name: "N3 note exactly 255 characters",
			in:   entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense, Note: strings.Repeat("a", 255)},
			want: entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense, Note: strings.Repeat("a", 255)},
		},
		{
			name: "N5 note 255 characters with spaces around is trimmed and accepted",
			in:   entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense, Note: "  " + strings.Repeat("a", 255) + "  "},
			want: entities.Input{Amount: 1250, Date: testDate, Type: entities.Expense, Note: strings.Repeat("a", 255)},
		},

		// --- [single][error]: 2 frames, several problems at once ---
		{
			name:    "X2 amount 0 + type unknown + note 256",
			in:      entities.Input{Amount: 0, Date: testDate, Type: "transfer", Note: strings.Repeat("a", 256)},
			wantErr: "amount must be greater than 0",
		},
		{
			name:    "X3 type unknown + note 256",
			in:      entities.Input{Amount: 1250, Date: testDate, Type: "transfer", Note: strings.Repeat("a", 256)},
			wantErr: "type must be 'income' or 'expense'",
		},

		// --- date: 7 new frames ---
		{
			name:    "D2 empty date",
			in:      entities.Input{Amount: 1250, Type: entities.Expense, Date: ""},
			wantErr: "date is required",
		},
		{
			name:    "D3 date with only spaces",
			in:      entities.Input{Amount: 1250, Type: entities.Expense, Date: "   "},
			wantErr: "date is required",
		},
		{
			name:    "D4 date with the wrong shape",
			in:      entities.Input{Amount: 1250, Type: entities.Expense, Date: "2026-1-5"},
			wantErr: "date must be a real day in the form YYYY-MM-DD",
		},
		{
			name:    "D5 date that is not a real day",
			in:      entities.Input{Amount: 1250, Type: entities.Expense, Date: "2026-02-30"},
			wantErr: "date must be a real day in the form YYYY-MM-DD",
		},
		{
			name: "D6 leap day",
			in:   entities.Input{Amount: 1250, Type: entities.Expense, Date: "2024-02-29"},
			want: entities.Input{Amount: 1250, Type: entities.Expense, Date: "2024-02-29"},
		},
		{
			name: "D7 date with spaces around is trimmed and accepted",
			in:   entities.Input{Amount: 1250, Type: entities.Expense, Date: "  2026-03-15  "},
			want: entities.Input{Amount: 1250, Type: entities.Expense, Date: "2026-03-15"},
		},
		{
			name:    "X4 date wrong + note 256",
			in:      entities.Input{Amount: 1250, Type: entities.Expense, Date: "2026-02-30", Note: strings.Repeat("a", 256)},
			wantErr: "date must be a real day in the form YYYY-MM-DD",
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
	return entities.Input{Amount: 1250, Type: entities.Expense, Date: testDate, CategoryID: categoryID}
}

// A category lookup that finds an active expense category with this id (accepts validInput(id))
func okCategory(id int64) *fakeCategoryGetter {
	return &fakeCategoryGetter{cat: activeCategory(id, entities.Expense)}
}

// TestCreate: 5 frames
func TestCreate_ReturnsSavedTransaction(t *testing.T) {
	saved := entities.Transaction{ID: 1, Amount: 1250, Type: entities.Expense}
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

func TestCreate_TrimsNoteSavedInRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	svc := NewTransactionService(repo, okCategory(3))

	in := validInput(3)
	in.Note = "  with team  "
	_, err := svc.Create(context.Background(), 7, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotInput.Note != "with team" {
		t.Errorf("repository got %q, want %q", repo.gotInput.Note, "with team")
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

// TestUpdate: 7 frames
func TestUpdate_ReturnUpdatedTransaction(t *testing.T) {
	updated := entities.Transaction{ID: 2, Amount: 1250, Type: entities.Expense}
	repo := &fakeTransactionRepo{tx: storedTransaction(), updated: updated}
	// The category is archived, but it is the one the transaction already has, so it is accepted.
	// This also proves Update passes the current category id to checkCategory.
	cats := &fakeCategoryGetter{cat: archivedCategory(5, entities.Expense)}
	svc := NewTransactionService(repo, cats)

	in := validInput(5)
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

func TestUpdate_TrimsNoteUpdatedInRepo(t *testing.T) {
	repo := &fakeTransactionRepo{tx: storedTransaction()}
	svc := NewTransactionService(repo, okCategory(5))

	in := validInput(5)
	in.Note = "  Fried rice "
	_, err := svc.Update(context.Background(), 7, 2, in)

	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if repo.gotInput.Note != "Fried rice" {
		t.Errorf("repository got Note: %q, want %q", repo.gotInput.Note, "Fried rice")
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

// TestList: 34 frames
func TestList_PassesFilterAndReturnsItems(t *testing.T) {
	salary := entities.Transaction{ID: 1, Amount: 5000, Type: entities.Income}
	lunch := entities.Transaction{ID: 2, Amount: 1250, Type: entities.Expense}

	tests := []struct {
		name      string
		filter    entities.ListFilter
		repoItems []entities.Transaction // what the repository returns for this filter
	}{
		{name: "F1 no filter", filter: entities.ListFilter{Page: 1}, repoItems: []entities.Transaction{salary, lunch}},
		{name: "F2 filter income", filter: entities.ListFilter{Page: 1, Type: entities.Income}, repoItems: []entities.Transaction{salary}},
		{name: "F3 filter expense", filter: entities.ListFilter{Page: 1, Type: entities.Expense}, repoItems: []entities.Transaction{lunch}},
		{name: "F6 category filter only", filter: entities.ListFilter{Page: 1, CategoryID: 5}, repoItems: []entities.Transaction{lunch}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{txs: tc.repoItems}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			got, err := svc.List(context.Background(), 7, tc.filter)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got.Items, tc.repoItems) {
				t.Errorf("got %+v, want %+v", got.Items, tc.repoItems)
			}
			if want := withDefaults(tc.filter); repo.gotFilter != want {
				t.Errorf("repository got filter %+v, want %+v", repo.gotFilter, want)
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

	got, err := svc.List(context.Background(), 7, entities.ListFilter{Page: 1})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Items == nil || len(got.Items) != 0 {
		t.Errorf("items = %#v, want an empty list that is not nil", got.Items)
	}
	if got.Total != 0 || got.TotalPages != 0 || !got.IsFirst || !got.IsLast {
		t.Errorf("got %+v, want total 0, total_pages 0, first and last", got)
	}
}

func TestList_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	got, err := svc.List(context.Background(), 7, entities.ListFilter{Page: 1})

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if got.Items != nil || got.Total != 0 {
		t.Errorf("got %+v, want an empty page", got)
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

// The filter as the repository must receive it: the defaults (size 20, sort date, order desc) filled in.
func withDefaults(f entities.ListFilter) entities.ListFilter {
	f.Size, f.Sort, f.Order = 20, entities.SortByDate, entities.Desc
	return f
}

// Frames G, Z, S, O, D, W that are valid: the repository receives the filter after the defaults and the trimming.
func TestList_NormalisesFilter(t *testing.T) {
	long := strings.Repeat("a", 100)
	tests := []struct {
		name   string
		filter entities.ListFilter
		want   entities.ListFilter // what the repository must receive
	}{
		{name: "G2 page 2", filter: entities.ListFilter{Page: 2}, want: entities.ListFilter{Page: 2, Size: 20, Sort: "date", Order: "desc"}},
		{name: "G3 largest page", filter: entities.ListFilter{Page: 1_000_000}, want: entities.ListFilter{Page: 1_000_000, Size: 20, Sort: "date", Order: "desc"}},
		{name: "Z2 size 50", filter: entities.ListFilter{Page: 1, Size: 50}, want: entities.ListFilter{Page: 1, Size: 50, Sort: "date", Order: "desc"}},
		{name: "Z3 smallest size", filter: entities.ListFilter{Page: 1, Size: 1}, want: entities.ListFilter{Page: 1, Size: 1, Sort: "date", Order: "desc"}},
		{name: "Z4 largest size", filter: entities.ListFilter{Page: 1, Size: 100}, want: entities.ListFilter{Page: 1, Size: 100, Sort: "date", Order: "desc"}},
		{name: "S2 sort by amount", filter: entities.ListFilter{Page: 1, Sort: entities.SortByAmount}, want: entities.ListFilter{Page: 1, Size: 20, Sort: "amount", Order: "desc"}},
		{name: "O2 order asc", filter: entities.ListFilter{Page: 1, Order: entities.Asc}, want: entities.ListFilter{Page: 1, Size: 20, Sort: "date", Order: "asc"}},
		{name: "D2 only from", filter: entities.ListFilter{Page: 1, From: "2026-01-01"}, want: entities.ListFilter{Page: 1, From: "2026-01-01", Size: 20, Sort: "date", Order: "desc"}},
		{name: "D3 only to", filter: entities.ListFilter{Page: 1, To: "2026-01-31"}, want: entities.ListFilter{Page: 1, To: "2026-01-31", Size: 20, Sort: "date", Order: "desc"}},
		{name: "D4 from and to are the same day", filter: entities.ListFilter{Page: 1, From: "2026-01-15", To: "2026-01-15"}, want: entities.ListFilter{Page: 1, From: "2026-01-15", To: "2026-01-15", Size: 20, Sort: "date", Order: "desc"}},
		{name: "W2 keyword is trimmed", filter: entities.ListFilter{Page: 1, Keyword: "  taxi  "}, want: entities.ListFilter{Page: 1, Keyword: "taxi", Size: 20, Sort: "date", Order: "desc"}},
		{name: "W3 keyword with only spaces", filter: entities.ListFilter{Page: 1, Keyword: "   "}, want: withDefaults(entities.ListFilter{Page: 1})},
		{name: "W4 keyword of 100 characters", filter: entities.ListFilter{Page: 1, Keyword: long}, want: entities.ListFilter{Page: 1, Keyword: long, Size: 20, Sort: "date", Order: "desc"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			_, err := svc.List(context.Background(), 7, tc.filter)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.gotFilter != tc.want {
				t.Errorf("repository got filter %+v, want %+v", repo.gotFilter, tc.want)
			}
		})
	}
}

// Frames G, Z, S, O, D, W that are errors: a ValidationError, and the repository is not called.
func TestList_RejectsBadFilter(t *testing.T) {
	tests := []struct {
		name    string
		filter  entities.ListFilter
		wantErr string
	}{
		{name: "G4 page 0 (pages count from 1)", filter: entities.ListFilter{Page: 0}, wantErr: "page must be between 1 and 1000000"},
		{name: "G5 page -1", filter: entities.ListFilter{Page: -1}, wantErr: "page must be between 1 and 1000000"},
		{name: "G6 page too large", filter: entities.ListFilter{Page: 1_000_001}, wantErr: "page must be between 1 and 1000000"},
		{name: "Z5 size -1", filter: entities.ListFilter{Page: 1, Size: -1}, wantErr: "size must be between 1 and 100"},
		{name: "Z6 size 101", filter: entities.ListFilter{Page: 1, Size: 101}, wantErr: "size must be between 1 and 100"},
		{name: "S3 unknown sort", filter: entities.ListFilter{Page: 1, Sort: "name"}, wantErr: "sort must be 'date' or 'amount'"},
		{name: "O3 unknown order", filter: entities.ListFilter{Page: 1, Order: "up"}, wantErr: "order must be 'asc' or 'desc'"},
		{name: "D5 from is not a day", filter: entities.ListFilter{Page: 1, From: "2026-1-5"}, wantErr: "from must be a real day in the form YYYY-MM-DD"},
		{name: "D6 to is not a real day", filter: entities.ListFilter{Page: 1, To: "2026-02-30"}, wantErr: "to must be a real day in the form YYYY-MM-DD"},
		{name: "D7 from later than to", filter: entities.ListFilter{Page: 1, From: "2026-02-01", To: "2026-01-31"}, wantErr: "from must not be after to"},
		{name: "W5 keyword of 101 characters", filter: entities.ListFilter{Page: 1, Keyword: strings.Repeat("a", 101)}, wantErr: "keyword must be at most 100 characters"},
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
			if ve.Message != tc.wantErr {
				t.Errorf("error message = %q, want %q", ve.Message, tc.wantErr)
			}
			if repo.calls != 0 {
				t.Errorf("repository was called %d times, want 0", repo.calls)
			}
		})
	}
}

// Frames V: the page numbers built from the repository's total.
func TestList_BuildsPageNumbers(t *testing.T) {
	item := entities.Transaction{ID: 1}
	tests := []struct {
		name                string
		page, total         int
		wantPages           int
		wantFirst, wantLast bool
	}{
		{name: "V1 one page only", page: 1, total: 2, wantPages: 1, wantFirst: true, wantLast: true},
		{name: "V2 a page in the middle", page: 2, total: 45, wantPages: 3, wantFirst: false, wantLast: false},
		{name: "V3 the last page", page: 3, total: 45, wantPages: 3, wantFirst: false, wantLast: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{txs: []entities.Transaction{item}, total: tc.total}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			got, err := svc.List(context.Background(), 7, entities.ListFilter{Page: tc.page})

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Page != tc.page || got.Size != 20 || got.Total != tc.total {
				t.Errorf("page %d, size %d, total %d; want %d, 20, %d", got.Page, got.Size, got.Total, tc.page, tc.total)
			}
			if got.TotalPages != tc.wantPages || got.IsFirst != tc.wantFirst || got.IsLast != tc.wantLast {
				t.Errorf("total_pages %d, first %v, last %v; want %d, %v, %v", got.TotalPages, got.IsFirst, got.IsLast, tc.wantPages, tc.wantFirst, tc.wantLast)
			}
		})
	}
}

// TestGetByID: 3 frames
func TestGetByID_ReturnsTransaction(t *testing.T) {
	found := entities.Transaction{ID: 3, Amount: 1250, Type: entities.Expense}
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

// TestSummary: 13 frames (the first 8 are here; the others are in the tests below)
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

			got, err := svc.Summary(context.Background(), 7, entities.SummaryFilter{})

			want := entities.Summary{TotalIncome: tc.income, TotalExpense: tc.expense, Balance: tc.wantBalance}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, want) {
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

	got, err := svc.Summary(context.Background(), 7, entities.SummaryFilter{})

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	emptySummary := entities.Summary{}
	if !reflect.DeepEqual(got, emptySummary) {
		t.Errorf("got %+v, want an empty summary", got)
	}
}

// Frames M2 and C2: the date range goes to the repository unchanged, and the category rows come back as they are.
func TestSummary_PassesFilterAndReturnsCategoryRows(t *testing.T) {
	rows := []entities.CategoryTotal{
		{ID: 20, Name: "Salary", Type: entities.Income, Total: 5000, Count: 1},
		{ID: 3, Name: "Groceries", Type: entities.Expense, Total: 1250, Count: 2},
	}
	repo := &fakeTransactionRepo{summary: entities.Summary{TotalIncome: 5000, TotalExpense: 1250, ByCategory: rows}}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})
	filter := entities.SummaryFilter{From: "2026-01-01", To: "2026-01-31"}

	got, err := svc.Summary(context.Background(), 7, filter)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotSummaryFilter != filter {
		t.Errorf("repository got filter %+v, want %+v", repo.gotSummaryFilter, filter)
	}
	if !reflect.DeepEqual(got.ByCategory, rows) {
		t.Errorf("by_category = %+v, want %+v", got.ByCategory, rows)
	}
}

// Frames M3, M4, M5: a bad date range is a ValidationError and the repository is not called.
func TestSummary_RejectsBadDateRange(t *testing.T) {
	tests := []struct {
		name    string
		filter  entities.SummaryFilter
		wantErr string
	}{
		{name: "M3 from is not a day", filter: entities.SummaryFilter{From: "2026-1-5"}, wantErr: "from must be a real day in the form YYYY-MM-DD"},
		{name: "M4 to is not a real day", filter: entities.SummaryFilter{To: "2026-02-30"}, wantErr: "to must be a real day in the form YYYY-MM-DD"},
		{name: "M5 from later than to", filter: entities.SummaryFilter{From: "2026-02-01", To: "2026-01-31"}, wantErr: "from must not be after to"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			_, err := svc.Summary(context.Background(), 7, tc.filter)

			var ve *entities.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected a ValidationError, received %v", err)
			}
			if ve.Message != tc.wantErr {
				t.Errorf("error message = %q, want %q", ve.Message, tc.wantErr)
			}
			if repo.calls != 0 {
				t.Errorf("repository was called %d times, want 0", repo.calls)
			}
		})
	}
}

// ----- Export (TSL 2.9: 25 frames) -----

// The export filter as the repository must receive it: sort date and order desc filled in.
func exportDefaults(f entities.ExportFilter) entities.ExportFilter {
	f.Sort, f.Order = entities.SortByDate, entities.Desc
	return f
}

// Frames F1, F2, F3, F6 with R1: the rows reach yield in order, the repository gets the normalised filter and the limit.
func TestExport_StreamsRowsToYield(t *testing.T) {
	salary := entities.Transaction{ID: 1, Amount: 5000, Type: entities.Income}
	lunch := entities.Transaction{ID: 2, Amount: 1250, Type: entities.Expense}

	tests := []struct {
		name   string
		filter entities.ExportFilter
	}{
		{name: "F1 no filter", filter: entities.ExportFilter{}},
		{name: "F2 filter income", filter: entities.ExportFilter{Type: entities.Income}},
		{name: "F3 filter expense", filter: entities.ExportFilter{Type: entities.Expense}},
		{name: "F6 category filter only", filter: entities.ExportFilter{CategoryID: 5}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{exportCount: 2, streamRows: []entities.Transaction{salary, lunch}}
			svc := NewTransactionService(repo, &fakeCategoryGetter{}, WithMaxExportRows(3))

			var got []entities.Transaction
			err := svc.Export(context.Background(), 7, tc.filter, func(tx entities.Transaction) error {
				got = append(got, tx)
				return nil
			})

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got, []entities.Transaction{salary, lunch}) {
				t.Errorf("yield received %+v, want the 2 rows in order", got)
			}
			want := exportDefaults(tc.filter)
			if repo.gotCountFilter != want || repo.gotStreamFilter != want {
				t.Errorf("count got %+v, stream got %+v, want both %+v", repo.gotCountFilter, repo.gotStreamFilter, want)
			}
			if repo.gotUserID != 7 {
				t.Errorf("repository got userID %d, want 7", repo.gotUserID)
			}
			if repo.countCalls != 1 || repo.streamCalls != 1 || repo.gotStreamLimit != 3 {
				t.Errorf("count calls %d, stream calls %d, limit %d; want 1, 1, 3", repo.countCalls, repo.streamCalls, repo.gotStreamLimit)
			}
		})
	}
}

// Frames S, O, D, W that are valid: the repository receives the filter after the defaults and the trimming.
func TestExport_NormalisesFilter(t *testing.T) {
	long := strings.Repeat("a", 100)
	tests := []struct {
		name   string
		filter entities.ExportFilter
		want   entities.ExportFilter // what the repository must receive
	}{
		{name: "S2 sort by amount", filter: entities.ExportFilter{Sort: entities.SortByAmount}, want: entities.ExportFilter{Sort: "amount", Order: "desc"}},
		{name: "O2 order asc", filter: entities.ExportFilter{Order: entities.Asc}, want: entities.ExportFilter{Sort: "date", Order: "asc"}},
		{name: "D2 only from", filter: entities.ExportFilter{From: "2026-01-01"}, want: exportDefaults(entities.ExportFilter{From: "2026-01-01"})},
		{name: "D3 only to", filter: entities.ExportFilter{To: "2026-01-31"}, want: exportDefaults(entities.ExportFilter{To: "2026-01-31"})},
		{name: "D4 from and to are the same day", filter: entities.ExportFilter{From: "2026-01-15", To: "2026-01-15"}, want: exportDefaults(entities.ExportFilter{From: "2026-01-15", To: "2026-01-15"})},
		{name: "W2 keyword is trimmed", filter: entities.ExportFilter{Keyword: "  taxi  "}, want: exportDefaults(entities.ExportFilter{Keyword: "taxi"})},
		{name: "W3 keyword with only spaces", filter: entities.ExportFilter{Keyword: "   "}, want: exportDefaults(entities.ExportFilter{})},
		{name: "W4 keyword of 100 characters", filter: entities.ExportFilter{Keyword: long}, want: exportDefaults(entities.ExportFilter{Keyword: long})},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})

			err := svc.Export(context.Background(), 7, tc.filter, func(entities.Transaction) error { return nil })

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.gotCountFilter != tc.want || repo.gotStreamFilter != tc.want {
				t.Errorf("count got %+v, stream got %+v, want both %+v", repo.gotCountFilter, repo.gotStreamFilter, tc.want)
			}
		})
	}
}

// Frames F, S, O, D, W that are errors: a ValidationError, and the repository is not called at all.
func TestExport_RejectsBadFilter(t *testing.T) {
	tests := []struct {
		name    string
		filter  entities.ExportFilter
		wantErr string
	}{
		{name: "F4 unknown type", filter: entities.ExportFilter{Type: "transfer"}, wantErr: "type must be 'income' or 'expense'"},
		{name: "F5 wrong case type", filter: entities.ExportFilter{Type: "Income"}, wantErr: "type must be 'income' or 'expense'"},
		{name: "S3 unknown sort", filter: entities.ExportFilter{Sort: "name"}, wantErr: "sort must be 'date' or 'amount'"},
		{name: "O3 unknown order", filter: entities.ExportFilter{Order: "up"}, wantErr: "order must be 'asc' or 'desc'"},
		{name: "D5 from is not a day", filter: entities.ExportFilter{From: "2026-1-5"}, wantErr: "from must be a real day in the form YYYY-MM-DD"},
		{name: "D6 to is not a real day", filter: entities.ExportFilter{To: "2026-02-30"}, wantErr: "to must be a real day in the form YYYY-MM-DD"},
		{name: "D7 from later than to", filter: entities.ExportFilter{From: "2026-02-01", To: "2026-01-31"}, wantErr: "from must not be after to"},
		{name: "W5 keyword of 101 characters", filter: entities.ExportFilter{Keyword: strings.Repeat("a", 101)}, wantErr: "keyword must be at most 100 characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{}
			svc := NewTransactionService(repo, &fakeCategoryGetter{})
			yielded := 0

			err := svc.Export(context.Background(), 7, tc.filter, func(entities.Transaction) error { yielded++; return nil })

			var ve *entities.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected a ValidationError, received %v", err)
			}
			if ve.Message != tc.wantErr {
				t.Errorf("error message = %q, want %q", ve.Message, tc.wantErr)
			}
			if repo.countCalls != 0 || repo.streamCalls != 0 || yielded != 0 {
				t.Errorf("count calls %d, stream calls %d, yield calls %d; want all 0", repo.countCalls, repo.streamCalls, yielded)
			}
		})
	}
}

// Frames R2, R3, R4: the row limit.
func TestExport_RowLimit(t *testing.T) {
	tests := []struct {
		name      string
		opts      []Option
		count     int
		wantErr   string // "" = allowed
		wantLimit int    // what Stream must receive when allowed
	}{
		{name: "R2 exactly the limit is allowed", opts: []Option{WithMaxExportRows(3)}, count: 3, wantLimit: 3},
		{name: "R3 one more than the limit", opts: []Option{WithMaxExportRows(3)}, count: 4, wantErr: "too many rows to export (max 3), narrow the filters"},
		{name: "R4 one more than the default limit", count: 100_001, wantErr: "too many rows to export (max 100000), narrow the filters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{exportCount: tc.count}
			svc := NewTransactionService(repo, &fakeCategoryGetter{}, tc.opts...)

			err := svc.Export(context.Background(), 7, entities.ExportFilter{}, func(entities.Transaction) error { return nil })

			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if repo.streamCalls != 1 || repo.gotStreamLimit != tc.wantLimit {
					t.Errorf("stream calls %d, limit %d; want 1, %d", repo.streamCalls, repo.gotStreamLimit, tc.wantLimit)
				}
				return
			}
			var ve *entities.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected a ValidationError, received %v", err)
			}
			if ve.Message != tc.wantErr {
				t.Errorf("error message = %q, want %q", ve.Message, tc.wantErr)
			}
			if repo.streamCalls != 0 {
				t.Errorf("stream was called %d times, want 0", repo.streamCalls)
			}
		})
	}
}

// Frame C1: Count fails, nothing is streamed.
func TestExport_CountErrorIsReturned(t *testing.T) {
	repo := &fakeTransactionRepo{countErr: errBoom}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	err := svc.Export(context.Background(), 7, entities.ExportFilter{}, func(entities.Transaction) error { return nil })

	if !errors.Is(err, errBoom) {
		t.Fatalf("error = %v, want %v", err, errBoom)
	}
	if repo.streamCalls != 0 {
		t.Errorf("stream was called %d times, want 0", repo.streamCalls)
	}
}

// Frame T1: Stream fails, the error is returned unchanged.
func TestExport_StreamErrorIsReturned(t *testing.T) {
	repo := &fakeTransactionRepo{exportCount: 1, streamErr: errBoom}
	svc := NewTransactionService(repo, &fakeCategoryGetter{})

	err := svc.Export(context.Background(), 7, entities.ExportFilter{}, func(entities.Transaction) error { return nil })

	if !errors.Is(err, errBoom) {
		t.Fatalf("error = %v, want %v", err, errBoom)
	}
}
