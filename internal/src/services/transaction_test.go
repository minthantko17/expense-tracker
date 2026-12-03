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

// TestCreate: 4 frames
func TestCreate_ReturnsSavedTransaction(t *testing.T) {
	saved := entities.Transaction{ID: 1, Title: "Lunch", Amount: 1250, Type: entities.Expense}
	repo := &fakeTransactionRepo{tx: saved}
	svc := NewTransactionService(repo)

	got, err := svc.Create(context.Background(), 7,
		entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense})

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
}

func TestCreate_TrimsTitleSavedInRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	svc := NewTransactionService(repo)

	_, err := svc.Create(
		context.Background(),
		7,
		entities.Input{Title: "  Lunch  ", Amount: 1250, Type: entities.Expense},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotInput.Title != "Lunch" {
		t.Errorf("repository got %q, want %q", repo.gotInput.Title, "Lunch")
	}
}

func TestCreate_InvalidInputDoesNotCallRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	svc := NewTransactionService(repo)

	_, err := svc.Create(
		context.Background(),
		7,
		entities.Input{Title: "Lunch", Amount: 0, Type: entities.Expense}, // 0 not allowed
	)

	var ve *entities.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, received %v", err)
	}
	if repo.calls != 0 {
		t.Errorf("repository was called %d times, want 0", repo.calls)
	}
}

func TestCreate_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo)

	got, err := svc.Create(
		context.Background(),
		7,
		entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense},
	)

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

// TestUpdate: 5 frames
func TestUpdate_ReturnUpdatedTransaction(t *testing.T) {
	updated := entities.Transaction{ID: 2, Title: "Dinner", Amount: 1250, Type: entities.Expense}
	repo := &fakeTransactionRepo{tx: updated}
	svc := NewTransactionService(repo)

	got, err := svc.Update(
		context.Background(),
		8,
		2,
		entities.Input{Title: "Dinner", Amount: 1250, Type: entities.Expense},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != updated {
		t.Errorf("got %+v, want %+v", got, updated)
	}
	if repo.gotUserID != 8 || repo.gotID != 2 {
		t.Errorf("repository got userID %d, id %d", repo.gotUserID, repo.gotID)
	}
}

func TestUpdate_TrimsTitleUpdatedInRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	svc := NewTransactionService(repo)

	_, err := svc.Update(
		context.Background(),
		7,
		2,
		entities.Input{Title: "  Lunch  ", Amount: 1300, Type: entities.Expense, Note: "  Fried rice "},
	)
	if err != nil {
		t.Fatalf("unexpected error %v", err)
	}
	if repo.gotInput.Title != "Lunch" || repo.gotInput.Note != "Fried rice" {
		t.Errorf("repository got Title: %q, Note: %q, want %q, %q", repo.gotInput.Title, repo.gotInput.Note, "Lunch", "Fried rice")
	}
}

func TestUpdate_InvalidInputDoesNotCallRepo(t *testing.T) {
	repo := &fakeTransactionRepo{}
	svc := NewTransactionService(repo)

	_, err := svc.Update(
		context.Background(),
		7,
		2,
		entities.Input{Title: "Lunch", Amount: 0, Type: entities.Expense}, // 0 not allowed
	)

	var ve *entities.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, received %v", err)
	}
	if repo.calls != 0 {
		t.Errorf("repository was called %d times, want 0", repo.calls)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	repo := &fakeTransactionRepo{err: entities.ErrNotFound}
	svc := NewTransactionService(repo)

	got, err := svc.Update(
		context.Background(),
		7,
		2,
		entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense},
	)

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

func TestUpdate_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo)

	got, err := svc.Update(
		context.Background(),
		7,
		2,
		entities.Input{Title: "Lunch", Amount: 1250, Type: entities.Expense},
	)

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

// TestList: 7 frames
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
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &fakeTransactionRepo{txs: tc.repoItems}
			svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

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
			svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

	err := svc.Delete(context.Background(), 7, 3)

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
}

func TestDelete_RepoErrorIsReturned(t *testing.T) {
	mockError := errors.New("mock-db-error")
	repo := &fakeTransactionRepo{err: mockError}
	svc := NewTransactionService(repo)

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
			svc := NewTransactionService(repo)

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
	svc := NewTransactionService(repo)

	got, err := svc.Summary(context.Background(), 7)

	if !errors.Is(err, mockError) {
		t.Fatalf("error = %v, want %v", err, mockError)
	}
	emptySummary := entities.Summary{}
	if got != emptySummary {
		t.Errorf("got %+v, want an empty summary", got)
	}
}
