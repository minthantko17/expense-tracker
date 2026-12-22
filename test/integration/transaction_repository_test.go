//go:build integration

package integration

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/domain/repositories"
)

// A page size large enough for every row a test seeds
const allRows = 100

// ids returns the ids of the transactions, in the same order.
func ids(txs []entities.Transaction) []int64 {
	out := make([]int64, 0, len(txs))
	for _, tx := range txs {
		out = append(out, tx.ID)
	}
	return out
}

// TestTransactionRepo Create: 11 frames

func TestTransactionRepo_Create_SavesIncome(t *testing.T) { // U1 x T1 x A2 x L1 x N1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	repo := repositories.NewTransactionRepository(testDB)
	in := entities.Input{Amount: 1234, Type: entities.Income, Date: "2026-03-15", Note: "december", CategoryID: otherIncomeID}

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
	if got.Amount != in.Amount || got.Type != in.Type || got.Date != in.Date || got.Note != in.Note {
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

func TestTransactionRepo_Create_LeapDay(t *testing.T) { // DT2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewTransactionRepository(testDB)
	in := sampleTransactionInput()
	in.Date = "2024-02-29"

	got, err := repo.Create(context.Background(), me, in)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Date != "2024-02-29" {
		t.Errorf("Date = %q, want %q", got.Date, "2024-02-29")
	}
}

func TestTransactionRepo_Create_EmptyDate(t *testing.T) { // DT3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	in := sampleTransactionInput()
	in.Date = ""

	assertCreateRefused(t, me, in)
}

func TestTransactionRepo_Create_NotARealDay(t *testing.T) { // DT4
	resetTables(t)
	me := seedUser(t, "me@example.com")
	in := sampleTransactionInput()
	in.Date = "2026-02-30"

	assertCreateRefused(t, me, in)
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
	if got.ID != id || got.Amount != want.Amount || got.Type != want.Type || got.Note != want.Note {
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
	wanted.Note = "Wanted"
	wantID := seedTransaction(t, me, wanted, hoursAgo(2))
	seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.GetByID(context.Background(), me, wantID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != wantID || got.Note != "Wanted" {
		t.Errorf("got id %d, note %q; want id %d, note %q", got.ID, got.Note, wantID, "Wanted")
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

// TestTransactionRepo List: 30 frames (the first 8 are here, the others after them)

// seeds my rows (inserted in a mixed order, so the id order and the time order differ) and the other user's rows.
// Returns my ids: the income (day 20, recorded 3h ago), the older expense (day 10, recorded 2h ago) and the
// newer expense (day 1, recorded 1h ago). The days are in the opposite order of the recording times,
// so the day (and not created_at) is what decides the order.
func seedListRows(t *testing.T, me, other int64) (income, oldExpense, newExpense int64) {
	t.Helper()
	inc, exp := withType(sampleTransactionInput(), entities.Income), withType(sampleTransactionInput(), entities.Expense)
	inc.Date = "2026-03-20"
	oldExp, newExp := exp, exp
	oldExp.Date, newExp.Date = "2026-03-10", "2026-03-01"

	newExpense = seedTransaction(t, me, newExp, hoursAgo(1))
	income = seedTransaction(t, me, inc, hoursAgo(3))
	oldExpense = seedTransaction(t, me, oldExp, hoursAgo(2))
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

	got, total, err := repo.List(context.Background(), me, entities.ListFilter{Page: 1, Size: allRows})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Error("got nil, want an empty list")
	}
	if len(got) != 0 || total != 0 {
		t.Errorf("got %d rows, total %d; want 0, 0", len(got), total)
	}
}

func TestTransactionRepo_List_NoFilter(t *testing.T) { // R2 x X2 x F1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	income, oldExpense, newExpense := seedListRows(t, me, other)
	repo := repositories.NewTransactionRepository(testDB)

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{Page: 1, Size: allRows})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []int64{income, oldExpense, newExpense} // newest day first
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

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{Type: entities.Income, Page: 1, Size: allRows})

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

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{Type: entities.Expense, Page: 1, Size: allRows})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []int64{oldExpense, newExpense} // still newest day first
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

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{CategoryID: gym, Page: 1, Size: allRows})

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

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{Page: 1, Size: allRows})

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

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{Type: entities.Income, Page: 1, Size: allRows})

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

// seedRow adds one row with plain SQL. categoryID 0 = the built-in "Other" of the type.
func seedRow(t *testing.T, userID int64, typ entities.Type, date string, amount int64, note string, categoryID int64, createdAt time.Time) int64 {
	t.Helper()
	in := withType(sampleTransactionInput(), typ)
	in.Date, in.Amount, in.Note = date, amount, note
	if categoryID != 0 {
		in.CategoryID = categoryID
	}
	return seedTransaction(t, userID, in, createdAt)
}

// Frame R4: the same day, different seconds: the one recorded later comes first.
func TestTransactionRepo_List_SameDayLaterRecordedFirst(t *testing.T) { // R4
	resetTables(t)
	me := seedUser(t, "me@example.com")
	// the row recorded later is inserted first, so it has the lower id: only created_at can put it first
	later := seedRow(t, me, entities.Expense, "2026-03-15", 100, "", 0, hoursAgo(1))
	earlier := seedRow(t, me, entities.Expense, "2026-03-15", 100, "", 0, hoursAgo(3))
	repo := repositories.NewTransactionRepository(testDB)

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{Page: 1, Size: allRows})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []int64{later, earlier}; !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want %v", ids(got), want)
	}
}

// Frames D2 to D5: the date range. Rows are on 3 Jan, 15 Jan, 31 Jan and 1 Feb. Both ends are included.
func TestTransactionRepo_List_DateRange(t *testing.T) {
	resetTables(t)
	me := seedUser(t, "me@example.com")
	jan3 := seedRow(t, me, entities.Expense, "2026-01-03", 100, "", 0, hoursAgo(1))
	jan15 := seedRow(t, me, entities.Expense, "2026-01-15", 100, "", 0, hoursAgo(1))
	jan31 := seedRow(t, me, entities.Expense, "2026-01-31", 100, "", 0, hoursAgo(1))
	feb1 := seedRow(t, me, entities.Expense, "2026-02-01", 100, "", 0, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	tests := []struct {
		name     string
		from, to string
		want     []int64 // newest day first
	}{
		{name: "D2 only from", from: "2026-01-15", want: []int64{feb1, jan31, jan15}},
		{name: "D3 only to", to: "2026-01-31", want: []int64{jan31, jan15, jan3}},
		{name: "D4 from and to are the same day", from: "2026-01-15", to: "2026-01-15", want: []int64{jan15}},
		{name: "D5 a range with no rows", from: "2026-03-01", to: "2026-03-31", want: []int64{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, total, err := repo.List(context.Background(), me, entities.ListFilter{From: tc.from, To: tc.to, Page: 1, Size: allRows})

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil || !slices.Equal(ids(got), tc.want) {
				t.Errorf("ids = %v, want %v", ids(got), tc.want)
			}
			if total != len(tc.want) {
				t.Errorf("total = %d, want %d", total, len(tc.want))
			}
		})
	}
}

// Frames K2 to K9: the keyword looks in the note and in the category name.
func TestTransactionRepo_List_Keyword(t *testing.T) {
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	gym := seedCategory(t, me, entities.Expense, "Gym", false)
	cycling := seedCategory(t, me, entities.Expense, "Cycling", false)
	row := func(note string, categoryID int64) int64 {
		return seedRow(t, me, entities.Expense, "2026-03-15", 100, note, categoryID, hoursAgo(1))
	}
	taxi := row("taxi to airport", 0)
	monthly := row("monthly fee", gym)          // "gym" is only in the category name
	cyclingTrip := row("cycling trip", cycling) // "cycling" is in the note and in the category name
	percent := row("50% off", 0)
	row("500 off", 0) // a "%" typed by the user must not act as a wildcard
	underscore := row("a_b", 0)
	row("axb", 0) // an "_" typed by the user must not act as a wildcard
	backslash := row(`back\slash`, 0)
	cafe := row("Café latte", 0)
	seedRow(t, other, entities.Expense, "2026-03-15", 100, "taxi to airport", 0, hoursAgo(1)) // never returned
	repo := repositories.NewTransactionRepository(testDB)

	tests := []struct {
		name    string
		keyword string
		want    []int64
	}{
		{name: "K2 note, other case", keyword: "TAXI", want: []int64{taxi}},
		{name: "K3 category name only", keyword: "gym", want: []int64{monthly}},
		{name: "K4 percent sign", keyword: "50%", want: []int64{percent}},
		{name: "K5 underscore", keyword: "a_b", want: []int64{underscore}},
		{name: "K6 backslash", keyword: `\`, want: []int64{backslash}},
		{name: "K7 matches nothing", keyword: "zzz", want: []int64{}},
		{name: "K8 note and category name of the same row: once", keyword: "cycling", want: []int64{cyclingTrip}},
		{name: "K9 not accent-sensitive", keyword: "cafe", want: []int64{cafe}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, total, err := repo.List(context.Background(), me, entities.ListFilter{Keyword: tc.keyword, Page: 1, Size: allRows})

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil || !slices.Equal(ids(got), tc.want) {
				t.Errorf("ids = %v, want %v", ids(got), tc.want)
			}
			if total != len(tc.want) {
				t.Errorf("total = %d, want %d", total, len(tc.want))
			}
		})
	}
}

// Frames S2 to S4: sorting by date (oldest first) and by amount, both ways.
// The two rows of 15 Jan show the tie-break: the one recorded later comes first.
func TestTransactionRepo_List_Sorting(t *testing.T) {
	resetTables(t)
	me := seedUser(t, "me@example.com")
	jan3 := seedRow(t, me, entities.Expense, "2026-01-03", 300, "", 0, hoursAgo(1))
	jan15Early := seedRow(t, me, entities.Expense, "2026-01-15", 100, "", 0, hoursAgo(5))
	jan15Late := seedRow(t, me, entities.Expense, "2026-01-15", 200, "", 0, hoursAgo(2))
	jan31 := seedRow(t, me, entities.Expense, "2026-01-31", 400, "", 0, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	tests := []struct {
		name   string
		filter entities.ListFilter
		want   []int64
	}{
		{name: "S2 date asc", filter: entities.ListFilter{Sort: entities.SortByDate, Order: entities.Asc}, want: []int64{jan3, jan15Late, jan15Early, jan31}},
		{name: "S3 amount desc", filter: entities.ListFilter{Sort: entities.SortByAmount, Order: entities.Desc}, want: []int64{jan31, jan3, jan15Late, jan15Early}},
		{name: "S4 amount asc", filter: entities.ListFilter{Sort: entities.SortByAmount, Order: entities.Asc}, want: []int64{jan15Early, jan15Late, jan3, jan31}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.filter.Page, tc.filter.Size = 1, allRows

			got, _, err := repo.List(context.Background(), me, tc.filter)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(ids(got), tc.want) {
				t.Errorf("ids = %v, want %v", ids(got), tc.want)
			}
		})
	}
}

// Frame S5: the same amount on different days: the newer day comes first, also when sorting asc.
func TestTransactionRepo_List_SameAmountNewerDayFirst(t *testing.T) { // S5
	resetTables(t)
	me := seedUser(t, "me@example.com")
	oldDay := seedRow(t, me, entities.Expense, "2026-01-03", 500, "", 0, hoursAgo(1))
	newDay := seedRow(t, me, entities.Expense, "2026-01-31", 500, "", 0, hoursAgo(3))
	smaller := seedRow(t, me, entities.Expense, "2026-01-15", 100, "", 0, hoursAgo(2))
	repo := repositories.NewTransactionRepository(testDB)

	got, _, err := repo.List(context.Background(), me, entities.ListFilter{Sort: entities.SortByAmount, Order: entities.Asc, Page: 1, Size: allRows})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := []int64{smaller, newDay, oldDay}; !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want %v", ids(got), want)
	}
}

// Frames P1 to P5: 5 rows with size 2. Rows 1, 3 and 5 are income, rows 2 and 4 are expense.
func TestTransactionRepo_List_Paging(t *testing.T) {
	resetTables(t)
	me := seedUser(t, "me@example.com")
	// row 1 is the newest day
	r5 := seedRow(t, me, entities.Income, "2026-03-01", 100, "", 0, hoursAgo(1))
	r3 := seedRow(t, me, entities.Income, "2026-03-03", 100, "", 0, hoursAgo(1))
	r1 := seedRow(t, me, entities.Income, "2026-03-05", 100, "", 0, hoursAgo(1))
	r4 := seedRow(t, me, entities.Expense, "2026-03-02", 100, "", 0, hoursAgo(1))
	r2 := seedRow(t, me, entities.Expense, "2026-03-04", 100, "", 0, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	tests := []struct {
		name      string
		filter    entities.ListFilter
		want      []int64
		wantTotal int
	}{
		{name: "P1 page 1", filter: entities.ListFilter{Page: 1, Size: 2}, want: []int64{r1, r2}, wantTotal: 5},
		{name: "P2 page 2", filter: entities.ListFilter{Page: 2, Size: 2}, want: []int64{r3, r4}, wantTotal: 5},
		{name: "P3 page 3 (the last, one row)", filter: entities.ListFilter{Page: 3, Size: 2}, want: []int64{r5}, wantTotal: 5},
		{name: "P4 page 4 (past the end)", filter: entities.ListFilter{Page: 4, Size: 2}, want: []int64{}, wantTotal: 5},
		{name: "P5 type filter: the total counts all the matching rows", filter: entities.ListFilter{Type: entities.Income, Page: 1, Size: 1}, want: []int64{r1}, wantTotal: 3},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, total, err := repo.List(context.Background(), me, tc.filter)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil || !slices.Equal(ids(got), tc.want) {
				t.Errorf("ids = %v, want %v", ids(got), tc.want)
			}
			if total != tc.wantTotal {
				t.Errorf("total = %d, want %d", total, tc.wantTotal)
			}
		})
	}
}

// Frame C1: every filter together, and sorting and paging on top.
func TestTransactionRepo_List_AllFiltersTogether(t *testing.T) { // C1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	gym := seedCategory(t, me, entities.Expense, "Gym", false)
	seedRow(t, me, entities.Expense, "2026-01-10", 300, "monthly pass", gym, hoursAgo(1))
	jan20 := seedRow(t, me, entities.Expense, "2026-01-20", 200, "monthly pass", gym, hoursAgo(1))
	seedRow(t, me, entities.Expense, "2026-01-31", 100, "monthly pass", gym, hoursAgo(1))
	// none of these may match
	seedRow(t, me, entities.Expense, "2026-01-09", 50, "monthly pass", gym, hoursAgo(1))   // before the range
	seedRow(t, me, entities.Expense, "2026-02-01", 50, "monthly pass", gym, hoursAgo(1))   // after the range
	seedRow(t, me, entities.Expense, "2026-01-15", 50, "something else", gym, hoursAgo(1)) // another keyword
	seedRow(t, me, entities.Expense, "2026-01-15", 50, "monthly pass", 0, hoursAgo(1))     // another category
	seedRow(t, me, entities.Income, "2026-01-15", 50, "monthly pass", 0, hoursAgo(1))      // another type
	seedRow(t, other, entities.Expense, "2026-01-15", 50, "monthly pass", 0, hoursAgo(1))  // another user
	repo := repositories.NewTransactionRepository(testDB)

	got, total, err := repo.List(context.Background(), me, entities.ListFilter{
		Type: entities.Expense, CategoryID: gym, From: "2026-01-10", To: "2026-01-31", Keyword: "PASS",
		Sort: entities.SortByAmount, Order: entities.Asc, Page: 2, Size: 1,
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// the 3 matching rows by amount asc are 100 (31 Jan), 200 (20 Jan) and 300 (10 Jan). Page 2 of size 1 is the 20 Jan row.
	if want := []int64{jan20}; !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want %v", ids(got), want)
	}
	if total != 3 {
		t.Errorf("total = %d, want 3", total)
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
	in := entities.Input{Amount: 999, Type: entities.Income, Date: "2026-04-01", Note: "changed", CategoryID: otherIncomeID}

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
	if got.Amount != in.Amount || got.Type != in.Type || got.Date != in.Date || got.Note != in.Note {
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
	in.Note = "Should not be saved"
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
	in := entities.Input{Amount: 1, Type: entities.Income, Date: "2026-04-01", Note: "mine now", CategoryID: otherIncomeID}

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

// TestTransactionRepo Summary: 12 frames (the first 5 are here, the others after them)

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

	got, err := repo.Summary(context.Background(), me, entities.SummaryFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := (entities.Summary{ByCategory: []entities.CategoryTotal{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want all zeros and an empty list (not nil)", got)
	}
}

func TestTransactionRepo_Summary_OnlyIncome(t *testing.T) { // S2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	seedAmount(t, me, entities.Income, 100)
	seedAmount(t, me, entities.Income, 250)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me, entities.SummaryFilter{})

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

	got, err := repo.Summary(context.Background(), me, entities.SummaryFilter{})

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

	got, err := repo.Summary(context.Background(), me, entities.SummaryFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TotalIncome != 1200 || got.TotalExpense != 34 {
		t.Errorf("income = %d, expense = %d; want 1200, 34", got.TotalIncome, got.TotalExpense)
	}
	if got.Balance != 0 {
		t.Errorf("Balance = %d, want 0 (the service calculates it)", got.Balance)
	}
	want := []entities.CategoryTotal{
		{ID: otherIncomeID, Name: "Other", Type: entities.Income, Total: 1200, Count: 2},
		{ID: otherExpenseID, Name: "Other", Type: entities.Expense, Total: 34, Count: 2},
	}
	if !reflect.DeepEqual(got.ByCategory, want) {
		t.Errorf("by_category = %+v, want %+v", got.ByCategory, want)
	}
}

func TestTransactionRepo_Summary_AmountsAboveInt32(t *testing.T) { // S5
	resetTables(t)
	me := seedUser(t, "me@example.com")
	seedAmount(t, me, entities.Income, 3_000_000_000)
	seedAmount(t, me, entities.Income, 3_000_000_000)
	seedAmount(t, me, entities.Expense, 5_000_000_000)
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me, entities.SummaryFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.TotalIncome != 6_000_000_000 || got.TotalExpense != 5_000_000_000 {
		t.Errorf("income = %d, expense = %d; want 6000000000, 5000000000", got.TotalIncome, got.TotalExpense)
	}
}

// Frames C1 to C3: one row for every category that has transactions.
func TestTransactionRepo_Summary_CategoryRows(t *testing.T) {
	resetTables(t)
	me := seedUser(t, "me@example.com")
	gym := seedCategory(t, me, entities.Expense, "Gym", false)
	food := seedCategory(t, me, entities.Expense, "Food", false)
	archived := seedCategory(t, me, entities.Expense, "Old", true)
	tieA := seedCategory(t, me, entities.Income, "TieA", false)
	tieB := seedCategory(t, me, entities.Income, "TieB", false)
	day := "2026-03-15"
	seedRow(t, me, entities.Expense, day, 100, "", gym, hoursAgo(1))
	seedRow(t, me, entities.Expense, day, 50, "", gym, hoursAgo(1))
	seedRow(t, me, entities.Expense, day, 400, "", food, hoursAgo(1))
	seedRow(t, me, entities.Expense, day, 25, "", archived, hoursAgo(1))
	seedRow(t, me, entities.Income, day, 70, "", tieB, hoursAgo(1))
	seedRow(t, me, entities.Income, day, 70, "", tieA, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Summary(context.Background(), me, entities.SummaryFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// by total, largest first; the two categories with the same total (70) by category id
	want := []entities.CategoryTotal{
		{ID: food, Name: "Food", Type: entities.Expense, Total: 400, Count: 1},
		{ID: gym, Name: "Gym", Type: entities.Expense, Total: 150, Count: 2}, // C1: two rows added up
		{ID: tieA, Name: "TieA", Type: entities.Income, Total: 70, Count: 1}, // C3: lower id first
		{ID: tieB, Name: "TieB", Type: entities.Income, Total: 70, Count: 1},
		{ID: archived, Name: "Old", Type: entities.Expense, IsArchived: true, Total: 25, Count: 1}, // C2
	}
	if !reflect.DeepEqual(got.ByCategory, want) {
		t.Errorf("by_category = %+v, want %+v", got.ByCategory, want)
	}
	if got.TotalIncome != 140 || got.TotalExpense != 575 {
		t.Errorf("income = %d, expense = %d; want 140, 575", got.TotalIncome, got.TotalExpense)
	}
}

// Frames R2 to R5: the date range. Rows are on 3 Jan (10), 15 Jan (20), 31 Jan (30) and 1 Feb (40). Both ends are included.
func TestTransactionRepo_Summary_DateRange(t *testing.T) {
	resetTables(t)
	me := seedUser(t, "me@example.com")
	seedRow(t, me, entities.Expense, "2026-01-03", 10, "", 0, hoursAgo(1))
	seedRow(t, me, entities.Expense, "2026-01-15", 20, "", 0, hoursAgo(1))
	seedRow(t, me, entities.Expense, "2026-01-31", 30, "", 0, hoursAgo(1))
	seedRow(t, me, entities.Expense, "2026-02-01", 40, "", 0, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	tests := []struct {
		name        string
		filter      entities.SummaryFilter
		wantExpense int64
		wantCount   int
	}{
		{name: "R2 only from", filter: entities.SummaryFilter{From: "2026-01-15"}, wantExpense: 90, wantCount: 3},
		{name: "R3 only to", filter: entities.SummaryFilter{To: "2026-01-31"}, wantExpense: 60, wantCount: 3},
		{name: "R4 from and to are the same day", filter: entities.SummaryFilter{From: "2026-01-15", To: "2026-01-15"}, wantExpense: 20, wantCount: 1},
		{name: "R5 a range with no rows", filter: entities.SummaryFilter{From: "2026-03-01", To: "2026-03-31"}, wantExpense: 0, wantCount: 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.Summary(context.Background(), me, tc.filter)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.TotalExpense != tc.wantExpense || got.TotalIncome != 0 {
				t.Errorf("income = %d, expense = %d; want 0, %d", got.TotalIncome, got.TotalExpense, tc.wantExpense)
			}
			if got.ByCategory == nil {
				t.Fatal("by_category is nil, want a list")
			}
			count := 0
			for _, c := range got.ByCategory {
				count += c.Count
			}
			if count != tc.wantCount {
				t.Errorf("rows counted = %d, want %d", count, tc.wantCount)
			}
		})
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
