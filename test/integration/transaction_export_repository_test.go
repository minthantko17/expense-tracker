//go:build integration

package integration

import (
	"context"
	"errors"
	"slices"
	"testing"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/domain/repositories"
)

// TSL: test-spec/integration/transaction-repository.tsl.md, sections 2.8 (Count: 9 frames) and 2.9 (Stream: 16 frames)

// A limit large enough for every row a test seeds
const exportAllRows = 1000

// streamAll runs Stream and returns the rows given to yield, in order.
func streamAll(t *testing.T, repo *repositories.TransactionRepository, userID int64, f entities.ExportFilter, limit int) []entities.Transaction {
	t.Helper()
	got := []entities.Transaction{}
	err := repo.Stream(context.Background(), userID, f, limit, func(tx entities.Transaction) error {
		got = append(got, tx)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream: unexpected error: %v", err)
	}
	return got
}

// The rows used by the filter frames of Count and Stream.
type exportData struct {
	me, other                int64
	gym                      int64
	salary, taxi, fee, fifty int64 // my rows
	big                      int64 // "500 off": must not match "50%"
}

// My rows (the other user has a "taxi" row too):
//
//	salary  income  2026-01-03  "salary"           Other
//	taxi    expense 2026-01-15  "Taxi to airport"  Other
//	fee     expense 2026-01-31  "monthly fee"      Gym (the word "gym" is only in the category name)
//	fifty   expense 2026-02-01  "50% off"          Other (recorded later than "500 off", so it comes first)
//	big     expense 2026-02-01  "500 off"          Other
func seedExportData(t *testing.T) exportData {
	t.Helper()
	d := exportData{}
	d.me = seedUser(t, "me@example.com")
	d.other = seedUser(t, "other@example.com")
	d.gym = seedCategory(t, d.me, entities.Expense, "Gym", false)

	d.salary = seedRow(t, d.me, entities.Income, "2026-01-03", 100, "salary", 0, hoursAgo(5))
	d.taxi = seedRow(t, d.me, entities.Expense, "2026-01-15", 200, "Taxi to airport", 0, hoursAgo(4))
	d.fee = seedRow(t, d.me, entities.Expense, "2026-01-31", 300, "monthly fee", d.gym, hoursAgo(3))
	d.fifty = seedRow(t, d.me, entities.Expense, "2026-02-01", 400, "50% off", 0, hoursAgo(1))
	d.big = seedRow(t, d.me, entities.Expense, "2026-02-01", 500, "500 off", 0, hoursAgo(2))
	seedRow(t, d.other, entities.Expense, "2026-01-15", 100, "taxi", 0, hoursAgo(1)) // another user: never counted or given
	return d
}

type exportFilterCase struct {
	name   string
	filter entities.ExportFilter
	want   []int64 // the ids Stream must give, in order (newest day first). Count must be their number
}

func exportFilterCases(d exportData) []exportFilterCase {
	return []exportFilterCase{
		{"F2_Income", entities.ExportFilter{Type: entities.Income}, []int64{d.salary}},
		{"F5_Category", entities.ExportFilter{CategoryID: d.gym}, []int64{d.fee}},
		{"D1_FromAndTo", entities.ExportFilter{From: "2026-01-15", To: "2026-01-31"}, []int64{d.fee, d.taxi}},
		{"K2_KeywordInNote", entities.ExportFilter{Keyword: "TAXI"}, []int64{d.taxi}},
		{"K3_KeywordInCategoryName", entities.ExportFilter{Keyword: "gym"}, []int64{d.fee}},
		{"K4_PercentSign", entities.ExportFilter{Keyword: "50%"}, []int64{d.fifty}},
		{"C1_Everything", entities.ExportFilter{Type: entities.Expense, CategoryID: d.gym, From: "2026-01-01", To: "2026-01-31", Keyword: "gym"}, []int64{d.fee}},
	}
}

// ----- Count: 9 frames -----

func TestTransactionRepo_Count_NoRows(t *testing.T) { // N1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Count(context.Background(), me, entities.ExportFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0 {
		t.Errorf("count = %d, want 0", got)
	}
}

func TestTransactionRepo_Count_OnlyMyRows(t *testing.T) { // N2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedListRows(t, me, other) // 3 rows of mine, 2 of the other user
	repo := repositories.NewTransactionRepository(testDB)

	got, err := repo.Count(context.Background(), me, entities.ExportFilter{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 3 {
		t.Errorf("count = %d, want 3", got)
	}
}

// F2, F5, D1, K2, K3, K4, C1. The number also equals the number of rows that Stream gives.
func TestTransactionRepo_Count_Filters(t *testing.T) {
	resetTables(t)
	d := seedExportData(t)
	repo := repositories.NewTransactionRepository(testDB)

	for _, c := range exportFilterCases(d) {
		t.Run(c.name, func(t *testing.T) {
			got, err := repo.Count(context.Background(), d.me, c.filter)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != len(c.want) {
				t.Errorf("count = %d, want %d", got, len(c.want))
			}
			if streamed := len(streamAll(t, repo, d.me, c.filter, exportAllRows)); streamed != got {
				t.Errorf("Stream gives %d rows, Count says %d", streamed, got)
			}
		})
	}
}

// ----- Stream: 16 frames -----

func TestTransactionRepo_Stream_NoRows(t *testing.T) { // R1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedTransaction(t, other, sampleTransactionInput(), hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)
	calls := 0

	err := repo.Stream(context.Background(), me, entities.ExportFilter{}, exportAllRows, func(entities.Transaction) error {
		calls++
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 0 {
		t.Errorf("yield was called %d times, want 0", calls)
	}
}

// R2: my 3 rows, newest day first (the days are in the opposite order of the recording times), with all fields.
func TestTransactionRepo_Stream_MyRowsNewestDayFirst(t *testing.T) { // R2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	income, oldExpense, newExpense := seedListRows(t, me, other)
	repo := repositories.NewTransactionRepository(testDB)

	got := streamAll(t, repo, me, entities.ExportFilter{}, exportAllRows)

	if want := []int64{income, oldExpense, newExpense}; !slices.Equal(ids(got), want) {
		t.Fatalf("ids = %v, want %v", ids(got), want)
	}
	for _, tx := range got {
		assertSameTransaction(t, tx, storedTransaction(t, tx.ID)) // every field, the date text and the category
	}
}

// F2, F5, D1, K2, K3, K4, C1
func TestTransactionRepo_Stream_Filters(t *testing.T) {
	resetTables(t)
	d := seedExportData(t)
	repo := repositories.NewTransactionRepository(testDB)

	for _, c := range exportFilterCases(d) {
		t.Run(c.name, func(t *testing.T) {
			got := streamAll(t, repo, d.me, c.filter, exportAllRows)

			if !slices.Equal(ids(got), c.want) {
				t.Errorf("ids = %v, want %v", ids(got), c.want)
			}
		})
	}
}

// S2, S4: sorting. The two rows of 15 Jan show the tie-break: the one recorded later comes first.
func TestTransactionRepo_Stream_Sorting(t *testing.T) {
	resetTables(t)
	me := seedUser(t, "me@example.com")
	jan3 := seedRow(t, me, entities.Expense, "2026-01-03", 300, "", 0, hoursAgo(1))
	jan15Early := seedRow(t, me, entities.Expense, "2026-01-15", 100, "", 0, hoursAgo(5))
	jan15Late := seedRow(t, me, entities.Expense, "2026-01-15", 200, "", 0, hoursAgo(2))
	jan31 := seedRow(t, me, entities.Expense, "2026-01-31", 400, "", 0, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	tests := []struct {
		name   string
		filter entities.ExportFilter
		want   []int64
	}{
		{"S2_DateAsc", entities.ExportFilter{Sort: entities.SortByDate, Order: entities.Asc}, []int64{jan3, jan15Late, jan15Early, jan31}},
		{"S4_AmountAsc", entities.ExportFilter{Sort: entities.SortByAmount, Order: entities.Asc}, []int64{jan15Early, jan15Late, jan3, jan31}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := streamAll(t, repo, me, tc.filter, exportAllRows)

			if !slices.Equal(ids(got), tc.want) {
				t.Errorf("ids = %v, want %v", ids(got), tc.want)
			}
		})
	}
}

func TestTransactionRepo_Stream_SameAmountNewerDayFirst(t *testing.T) { // S5
	resetTables(t)
	me := seedUser(t, "me@example.com")
	oldDay := seedRow(t, me, entities.Expense, "2026-01-03", 500, "", 0, hoursAgo(1))
	newDay := seedRow(t, me, entities.Expense, "2026-01-31", 500, "", 0, hoursAgo(3))
	smaller := seedRow(t, me, entities.Expense, "2026-01-15", 100, "", 0, hoursAgo(2))
	repo := repositories.NewTransactionRepository(testDB)

	got := streamAll(t, repo, me, entities.ExportFilter{Sort: entities.SortByAmount, Order: entities.Asc}, exportAllRows)

	if want := []int64{smaller, newDay, oldDay}; !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want %v", ids(got), want)
	}
}

func TestTransactionRepo_Stream_LimitCutsTheRows(t *testing.T) { // L1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	income, oldExpense, _ := seedListRows(t, me, other)
	repo := repositories.NewTransactionRepository(testDB)

	got := streamAll(t, repo, me, entities.ExportFilter{}, 2)

	if want := []int64{income, oldExpense}; !slices.Equal(ids(got), want) {
		t.Errorf("ids = %v, want the first 2 rows %v", ids(got), want)
	}
}

func TestTransactionRepo_Stream_ArchivedCategory(t *testing.T) { // A2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	old := seedCategory(t, me, entities.Expense, "Old", true)
	row := seedRow(t, me, entities.Expense, "2026-03-01", 100, "kept", old, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)

	got := streamAll(t, repo, me, entities.ExportFilter{}, exportAllRows)

	if len(got) != 1 || got[0].ID != row {
		t.Fatalf("got %+v, want only row %d", got, row)
	}
	if want := (entities.CategoryRef{ID: old, Name: "Old", IsArchived: true}); got[0].Category != want {
		t.Errorf("Category = %+v, want %+v", got[0].Category, want)
	}
}

func TestTransactionRepo_Stream_YieldErrorStopsReading(t *testing.T) { // Y1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	for day := 1; day <= 3; day++ {
		seedRow(t, me, entities.Expense, "2026-03-0"+string(rune('0'+day)), 100, "", 0, hoursAgo(1))
	}
	repo := repositories.NewTransactionRepository(testDB)
	errStop := errors.New("stop here")
	calls := 0

	err := repo.Stream(context.Background(), me, entities.ExportFilter{}, exportAllRows, func(entities.Transaction) error {
		calls++
		if calls == 2 {
			return errStop
		}
		return nil
	})

	if !errors.Is(err, errStop) {
		t.Fatalf("error = %v, want %v", err, errStop)
	}
	if calls != 2 {
		t.Errorf("yield was called %d times, want 2", calls)
	}
}

func TestTransactionRepo_Stream_CancelledContext(t *testing.T) { // Q1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	seedRow(t, me, entities.Expense, "2026-03-01", 100, "", 0, hoursAgo(1))
	repo := repositories.NewTransactionRepository(testDB)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := 0

	err := repo.Stream(ctx, me, entities.ExportFilter{}, exportAllRows, func(entities.Transaction) error {
		calls++
		return nil
	})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if calls != 0 {
		t.Errorf("yield was called %d times, want 0", calls)
	}
}
