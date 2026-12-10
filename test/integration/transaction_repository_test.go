//go:build integration

package integration

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/domain/repositories"
)

// ids returns the ids of the transactions, in the same order.
func ids(txs []entities.Transaction) []int64 {
	out := make([]int64, 0, len(txs))
	for _, tx := range txs {
		out = append(out, tx.ID)
	}
	return out
}

// TestTransactionRepo Create: 10 frames

func TestTransactionRepo_Create_SavesIncome(t *testing.T) { // U1 x T1 x A2 x L1 x N1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	repo := repositories.NewTransactionRepository(testDB)
	in := entities.Input{Title: "Salary", Amount: 1234, Type: entities.Income, Note: "december", CategoryID: otherIncomeID}

	got, err := repo.Create(context.Background(), me, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (entities.CategoryRef{ID: otherIncomeID, Name: "Other", IsArchived: false}); got.Category != want {
		t.Errorf("Category = %+v, want %+v", got.Category, want)
	}
	if got.ID <= 0 {
		t.Errorf("ID = %d, want greater than 0", got.ID)
	}
	if got.Title != in.Title || got.Amount != in.Amount || got.Type != in.Type || got.Note != in.Note {
		t.Errorf("got %+v, want the fields of %+v", got, in)
	}
	if got.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero, want the time set by the database")
	}
	if stored := storedTransaction(t, got.ID); stored != got {
		t.Errorf("stored %+v, want %+v", stored, got)
	}
	if _, err := repo.GetByID(context.Background(), me, got.ID); err != nil {
		t.Errorf("GetByID for the owner: %v", err)
	}
	if _, err := repo.GetByID(context.Background(), other, got.ID); !errors.Is(err, entities.ErrNotFound) {
		t.Errorf("GetByID for the other user: error = %v, want %v", err, entities.ErrNotFound)
	}
}

func TestTransactionRepo_Create_SavesExpense(t *testing.T) { // T2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewTransactionRepository(testDB)
	in := sampleTransactionInput()
	in.Type = entities.Expense

	got, err := repo.Create(context.Background(), me, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Type != entities.Expense {
		t.Errorf("Type = %q, want %q", got.Type, entities.Expense)
	}
}

func TestTransactionRepo_Create_AmountOne(t *testing.T) { // A1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewTransactionRepository(testDB)
	in := sampleTransactionInput()
	in.Amount = 1

	got, err := repo.Create(context.Background(), me, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Amount != 1 {
		t.Errorf("Amount = %d, want 1", got.Amount)
	}
}

func TestTransactionRepo_Create_Title255Characters(t *testing.T) { // L2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewTransactionRepository(testDB)
	in := sampleTransactionInput()
	in.Title = strings.Repeat("a", 255)

	got, err := repo.Create(context.Background(), me, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Title != in.Title {
		t.Errorf("Title has %d characters, want the full %d", len(got.Title), len(in.Title))
	}
}

func TestTransactionRepo_Create_EmptyNote(t *testing.T) { // N2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewTransactionRepository(testDB)
	in := sampleTransactionInput()
	in.Note = ""

	got, err := repo.Create(context.Background(), me, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Note != "" {
		t.Errorf("Note = %q, want empty", got.Note)
	}
}

func TestTransactionRepo_Create_UnknownType(t *testing.T) { // T3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	in := sampleTransactionInput()
	in.Type = entities.Type("other")

	assertCreateRefused(t, me, in)
}

func TestTransactionRepo_Create_AmountZero(t *testing.T) { // A3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	in := sampleTransactionInput()
	in.Amount = 0

	assertCreateRefused(t, me, in)
}

func TestTransactionRepo_Create_Title256Characters(t *testing.T) { // L3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	in := sampleTransactionInput()
	in.Title = strings.Repeat("a", 256)

	assertCreateRefused(t, me, in)
}

func TestTransactionRepo_Create_UnknownUser(t *testing.T) { // U2
	resetTables(t)
	lastID := seedUser(t, "me@example.com")

	assertCreateRefused(t, lastID+1000, sampleTransactionInput()) // nobody has this id
}

func TestTransactionRepo_Create_UnknownCategory(t *testing.T) { // K2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	in := sampleTransactionInput()
	in.CategoryID = otherExpenseID + 100000 // no category has this id

	assertCreateRefused(t, me, in)
}

// Checks that Create returns an error, an empty transaction, and saved nothing.
func assertCreateRefused(t *testing.T, userID int64, in entities.Input) {
	t.Helper()
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Create(context.Background(), userID, in)

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
	if n := countTransactions(t, 0); n != 0 {
		t.Errorf("transactions table has %d rows, want 0", n)
	}
}

// TestTransactionRepo GetByID: 5 frames

func TestTransactionRepo_GetByID_OnlyMyRowExists(t *testing.T) { // G1 x O1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	createdAt := hoursAgo(1)
	id := seedTransaction(t, me, sampleTransactionInput(), createdAt)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.GetByID(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := sampleTransactionInput()
	if got.ID != id || got.Title != want.Title || got.Amount != want.Amount || got.Type != want.Type || got.Note != want.Note {
		t.Errorf("got %+v, want id %d with the fields of %+v", got, id, want)
	}
	if !got.CreatedAt.Equal(createdAt) {
		t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, createdAt)
	}
}

func TestTransactionRepo_GetByID_ReturnsTheRightRow(t *testing.T) { // G1 x O2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedTransaction(t, me, sampleTransactionInput(), hoursAgo(3))
	wanted := sampleTransactionInput()
	wanted.Title = "Wanted"
	wantID := seedTransaction(t, me, wanted, hoursAgo(2))
	seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.GetByID(context.Background(), me, wantID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != wantID || got.Title != "Wanted" {
		t.Errorf("got id %d, title %q; want id %d, title %q", got.ID, got.Title, wantID, "Wanted")
	}
}

func TestTransactionRepo_GetByID_ArchivedCategory(t *testing.T) { // G1 x A2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	gym := seedCategory(t, me, entities.Expense, "Gym", true) // archived
	in := sampleTransactionInput()
	in.CategoryID = gym
	id := seedTransaction(t, me, in, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.GetByID(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (entities.CategoryRef{ID: gym, Name: "Gym", IsArchived: true}); got.Category != want {
		t.Errorf("Category = %+v, want %+v", got.Category, want)
	}
}

func TestTransactionRepo_GetByID_UnknownID(t *testing.T) { // G2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	lastID := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.GetByID(context.Background(), me, lastID+1000) // nobody has this id

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

func TestTransactionRepo_GetByID_OtherUsersRow(t *testing.T) { // G3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	othersID := seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.GetByID(context.Background(), me, othersID)

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

// TestTransactionRepo List: 7 frames

// seeds my rows (inserted in a mixed order, so the id order and the time order differ) and the other user's rows.
// Returns my ids: the income (3h ago), the older expense (2h ago) and the newer expense (1h ago).
func seedListRows(t *testing.T, me, other int64) (income, oldExpense, newExpense int64) {
	t.Helper()
	inc, exp := withType(sampleTransactionInput(), entities.Income), withType(sampleTransactionInput(), entities.Expense)

	newExpense = seedTransaction(t, me, exp, hoursAgo(1))
	income = seedTransaction(t, me, inc, hoursAgo(3))
	oldExpense = seedTransaction(t, me, exp, hoursAgo(2))
	seedTransaction(t, other, inc, hoursAgo(1))
	seedTransaction(t, other, exp, hoursAgo(2))
	return income, oldExpense, newExpense
}

func TestTransactionRepo_List_NoRows(t *testing.T) { // R1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.ListFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Error("got nil, want an empty list")
	}
	if len(got) != 0 {
		t.Errorf("got %d rows, want 0", len(got))
	}
}

func TestTransactionRepo_List_NoFilter(t *testing.T) { // R2 x X2 x F1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	income, oldExpense, newExpense := seedListRows(t, me, other)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.ListFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []int64{newExpense, oldExpense, income} // newest first
	if !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want %v", ids(got), want)
	}
}

func TestTransactionRepo_List_FilterIncome(t *testing.T) { // R2 x X2 x F2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	income, _, _ := seedListRows(t, me, other)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.ListFilter{Type: entities.Income})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ids(got), []int64{income}) {
		t.Errorf("ids = %v, want %v", ids(got), []int64{income})
	}
}

func TestTransactionRepo_List_FilterExpense(t *testing.T) { // R2 x X2 x F3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	_, oldExpense, newExpense := seedListRows(t, me, other)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.ListFilter{Type: entities.Expense})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []int64{newExpense, oldExpense} // still newest first
	if !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want %v", ids(got), want)
	}
}

func TestTransactionRepo_List_FilterCategory(t *testing.T) { // R2 x X2 x F5
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	gym := seedCategory(t, me, entities.Expense, "Gym", false)
	inGym := sampleTransactionInput()
	inGym.CategoryID = gym
	gymRow := seedTransaction(t, me, inGym, hoursAgo(2))
	seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1)) // "Other": must not appear
	seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.ListFilter{CategoryID: gym})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Equal(ids(got), []int64{gymRow}) {
		t.Errorf("ids = %v, want %v", ids(got), []int64{gymRow})
	}
}

func TestTransactionRepo_List_SameSecondHigherIDFirst(t *testing.T) { // R3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	sameTime := hoursAgo(1)
	first := seedTransaction(t, me, sampleTransactionInput(), sameTime)
	second := seedTransaction(t, me, sampleTransactionInput(), sameTime)
	third := seedTransaction(t, me, sampleTransactionInput(), sameTime)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.ListFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []int64{third, second, first}
	if !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want %v", ids(got), want)
	}
}

func TestTransactionRepo_List_FilterWithNoMatch(t *testing.T) { // F4
	resetTables(t)
	me := seedUser(t, "me@example.com")
	exp := sampleTransactionInput()
	exp.Type = entities.Expense
	seedTransaction(t, me, exp, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.ListFilter{Type: entities.Income})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Error("got nil, want an empty list")
	}
	if len(got) != 0 {
		t.Errorf("got %d rows, want 0", len(got))
	}
}

// TestTransactionRepo Update: 5 frames

func TestTransactionRepo_Update_ChangesMyRow(t *testing.T) { // W1 x V1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	createdAt := hoursAgo(2)
	id := seedTransaction(t, me, sampleTransactionInput(), createdAt)
	untouchedID := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	untouchedBefore := storedTransaction(t, untouchedID)
	repo := repositories.NewTransactionRepository(testDB)
	in := entities.Input{Title: "Salary", Amount: 999, Type: entities.Income, Note: "changed", CategoryID: otherIncomeID}

	got, err := repo.Update(context.Background(), me, id, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Category.ID != otherIncomeID {
		t.Errorf("Category ID = %d, want the new category %d", got.Category.ID, otherIncomeID)
	}
	if got.ID != id {
		t.Errorf("ID = %d, want %d", got.ID, id)
	}
	if got.Title != in.Title || got.Amount != in.Amount || got.Type != in.Type || got.Note != in.Note {
		t.Errorf("got %+v, want the fields of %+v", got, in)
	}
	if !got.CreatedAt.Equal(createdAt) {
		t.Errorf("CreatedAt = %v, want it unchanged (%v)", got.CreatedAt, createdAt)
	}
	if stored := storedTransaction(t, id); stored != got {
		t.Errorf("stored %+v, want %+v", stored, got)
	}
	if after := storedTransaction(t, untouchedID); after != untouchedBefore {
		t.Errorf("my other row changed: %+v, want %+v", after, untouchedBefore)
	}
}

func TestTransactionRepo_Update_SameValues(t *testing.T) { // V2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	before := storedTransaction(t, id)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Update(context.Background(), me, id, sampleTransactionInput())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != before {
		t.Errorf("got %+v, want %+v", got, before)
	}
}

func TestTransactionRepo_Update_AmountZero(t *testing.T) { // V3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	before := storedTransaction(t, id)
	repo := repositories.NewTransactionRepository(testDB)
	in := sampleTransactionInput()
	in.Title = "Should not be saved"
	in.Amount = 0

	got, err := repo.Update(context.Background(), me, id, in)

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if errors.Is(err, entities.ErrNotFound) {
		t.Errorf("a refused amount must not be reported as %v: %v", entities.ErrNotFound, err)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
	if after := storedTransaction(t, id); after != before {
		t.Errorf("row changed: %+v, want %+v", after, before)
	}
}

func TestTransactionRepo_Update_UnknownID(t *testing.T) { // W2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	lastID := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Update(context.Background(), me, lastID+1000, sampleTransactionInput()) // nobody has this id

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
}

func TestTransactionRepo_Update_OtherUsersRow(t *testing.T) { // W3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	othersID := seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	before := storedTransaction(t, othersID)
	repo := repositories.NewTransactionRepository(testDB)
	in := entities.Input{Title: "Hijacked", Amount: 1, Type: entities.Income, Note: "mine now", CategoryID: otherIncomeID}

	got, err := repo.Update(context.Background(), me, othersID, in)

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if got != (entities.Transaction{}) {
		t.Errorf("got %+v, want an empty transaction", got)
	}
	if after := storedTransaction(t, othersID); after != before {
		t.Errorf("the other user's row changed: %+v, want %+v", after, before)
	}
}

// TestTransactionRepo Delete: 3 frames

func TestTransactionRepo_Delete_MyRow(t *testing.T) { // D1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	id := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(2))
	myOtherID := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	othersID := seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	err := repo.Delete(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := repo.GetByID(context.Background(), me, id); !errors.Is(err, entities.ErrNotFound) {
		t.Errorf("GetByID after Delete: error = %v, want %v", err, entities.ErrNotFound)
	}
	if n := countTransactions(t, 0); n != 2 {
		t.Errorf("transactions table has %d rows, want 2", n)
	}
	storedTransaction(t, myOtherID) // fails the test if the row is gone
	storedTransaction(t, othersID)
}

func TestTransactionRepo_Delete_UnknownID(t *testing.T) { // D2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	lastID := seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	err := repo.Delete(context.Background(), me, lastID+1000) // nobody has this id

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	if n := countTransactions(t, 0); n != 1 {
		t.Errorf("transactions table has %d rows, want 1", n)
	}
}

func TestTransactionRepo_Delete_OtherUsersRow(t *testing.T) { // D3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	othersID := seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	err := repo.Delete(context.Background(), me, othersID)

	if !errors.Is(err, entities.ErrNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrNotFound)
	}
	storedTransaction(t, othersID) // fails the test if the row is gone
}

// TestTransactionRepo Summary: 5 frames

// seedAmount adds one row of the given type and amount for the user.
func seedAmount(t *testing.T, userID int64, typ entities.Type, amount int64) {
	t.Helper()
	in := withType(sampleTransactionInput(), typ)
	in.Amount = amount
	seedTransaction(t, userID, in, hoursAgo(1))
}

func TestTransactionRepo_Summary_NoRows(t *testing.T) { // S1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedAmount(t, other, entities.Income, 500)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != (entities.Summary{}) {
		t.Errorf("got %+v, want all zeros", got)
	}
}

func TestTransactionRepo_Summary_OnlyIncome(t *testing.T) { // S2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	seedAmount(t, me, entities.Income, 100)
	seedAmount(t, me, entities.Income, 250)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TotalIncome != 350 || got.TotalExpense != 0 {
		t.Errorf("income = %d, expense = %d; want 350, 0", got.TotalIncome, got.TotalExpense)
	}
}

func TestTransactionRepo_Summary_OnlyExpense(t *testing.T) { // S3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	seedAmount(t, me, entities.Expense, 100)
	seedAmount(t, me, entities.Expense, 250)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TotalIncome != 0 || got.TotalExpense != 350 {
		t.Errorf("income = %d, expense = %d; want 0, 350", got.TotalIncome, got.TotalExpense)
	}
}

func TestTransactionRepo_Summary_BothTypesIgnoresOtherUsers(t *testing.T) { // S4
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedAmount(t, me, entities.Income, 1000)
	seedAmount(t, me, entities.Income, 200)
	seedAmount(t, me, entities.Expense, 30)
	seedAmount(t, me, entities.Expense, 4)
	seedAmount(t, other, entities.Income, 70000)
	seedAmount(t, other, entities.Expense, 8000)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TotalIncome != 1200 || got.TotalExpense != 34 {
		t.Errorf("income = %d, expense = %d; want 1200, 34", got.TotalIncome, got.TotalExpense)
	}
	if got.Balance != 0 {
		t.Errorf("Balance = %d, want 0 (the service calculates it)", got.Balance)
	}
}

func TestTransactionRepo_Summary_AmountsAboveInt32(t *testing.T) { // S5
	resetTables(t)
	me := seedUser(t, "me@example.com")
	seedAmount(t, me, entities.Income, 3_000_000_000)
	seedAmount(t, me, entities.Income, 3_000_000_000)
	seedAmount(t, me, entities.Expense, 5_000_000_000)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TotalIncome != 6_000_000_000 || got.TotalExpense != 5_000_000_000 {
		t.Errorf("income = %d, expense = %d; want 6000000000, 5000000000", got.TotalIncome, got.TotalExpense)
	}
}

// TestTransactionRepo schema rule: 1 frame

func TestTransactionRepo_DeletingUserDeletesTheirTransactions(t *testing.T) { // X1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedTransaction(t, me, sampleTransactionInput(), hoursAgo(2))
	seedTransaction(t, me, sampleTransactionInput(), hoursAgo(1))
	othersID := seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))

	if _, err := testDB.Exec(`DELETE FROM users WHERE id = ?`, me); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	if n := countTransactions(t, me); n != 0 {
		t.Errorf("deleted user still has %d transactions, want 0", n)
	}
	storedTransaction(t, othersID) // fails the test if the other user's row is gone
}
