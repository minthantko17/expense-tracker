//go:build integration

package integration

import (
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
)

// seeds the caller and another user. Returns the caller's id, the caller's valid access token, and the other user's id.
func seedCallerAndOther(t *testing.T) (callerID int64, token string, otherID int64) {
	t.Helper()
	callerID = seedLoginUser(t, "caller@example.com")
	otherID = seedLoginUser(t, "other@example.com")
	return callerID, loginToken(t, "caller@example.com"), otherID
}

func idPath(id int64) string { return "/transactions/" + strconv.FormatInt(id, 10) }

// checks the fields of a transaction from a response against the stored row
func assertSameTransaction(t *testing.T, got, want entities.Transaction) {
	t.Helper()
	if got.ID != want.ID || got.Amount != want.Amount || got.Type != want.Type || got.Date != want.Date || got.Note != want.Note {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if got.Category != want.Category {
		t.Errorf("Category = %+v, want %+v", got.Category, want.Category)
	}
	if !got.CreatedAt.Equal(want.CreatedAt) {
		t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, want.CreatedAt)
	}
}

// The ids that GET, PUT and DELETE handle in the same way (frames I2-I4, J2-J4, D2-D4)
type badIDCase struct {
	name    string
	id      string
	status  int
	message string
}

func badIDCases(otherRowID, lastID int64) []badIDCase {
	return []badIDCase{
		{"AnotherUsersTransaction", strconv.FormatInt(otherRowID, 10), http.StatusNotFound, "transaction not found"},
		{"UnknownID", strconv.FormatInt(lastID+1000, 10), http.StatusNotFound, "transaction not found"},
		{"NotANumber", "abc", http.StatusBadRequest, "invalid id"},
	}
}

// TestAPI Create: 11 frames

func TestAPI_CreateTransaction_Valid(t *testing.T) { // C1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	in := entities.Input{Amount: 1234, Type: entities.Income, Date: "2026-03-15", Note: "december", CategoryID: otherIncomeID}

	rec := do(t, testHandler, http.MethodPost, "/transactions", token, in)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	got := decode[entities.Transaction](t, rec)
	if got.ID <= 0 || got.Amount != in.Amount || got.Type != in.Type || got.Date != in.Date || got.Note != in.Note {
		t.Errorf("got %+v, want an id and the fields of %+v", got, in)
	}
	if want := (entities.CategoryRef{ID: otherIncomeID, Name: "Other", IsArchived: false}); got.Category != want {
		t.Errorf("Category = %+v, want %+v", got.Category, want)
	}
	if n := countTransactions(t, callerID); n != 1 {
		t.Errorf("the caller has %d transactions, want 1 (the owner is the caller)", n)
	}
}

// G1 to G4: the category_id is refused (the rest of the body is valid)
func TestAPI_CreateTransaction_CategoryRefused(t *testing.T) {
	cases := []struct {
		name     string
		txType   entities.Type
		category func(t *testing.T, callerID, otherID int64) int64 // the category_id to send
		status   int
		message  string
	}{
		{"G1_Missing", entities.Expense, func(t *testing.T, callerID, otherID int64) int64 { return 0 },
			http.StatusBadRequest, "category_id is required"},
		{"G2_AnotherUsersCategory", entities.Expense, func(t *testing.T, callerID, otherID int64) int64 {
			return seedCategory(t, otherID, entities.Expense, "Theirs", false)
		}, http.StatusNotFound, "category not found"},
		{"G3_OtherType", entities.Income, func(t *testing.T, callerID, otherID int64) int64 { return otherExpenseID },
			http.StatusBadRequest, "category type must match transaction type"},
		{"G4_Archived", entities.Expense, func(t *testing.T, callerID, otherID int64) int64 {
			return seedCategory(t, callerID, entities.Expense, "Old", true)
		}, http.StatusConflict, "category is archived"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			callerID, token, otherID := seedCallerAndOther(t)
			in := sampleTransactionInput()
			in.Type = c.txType
			in.CategoryID = c.category(t, callerID, otherID)

			rec := do(t, testHandler, http.MethodPost, "/transactions", token, in)

			assertError(t, rec, c.status, c.message)
			if n := countTransactions(t, 0); n != 0 {
				t.Errorf("transactions table has %d rows, want 0", n)
			}
		})
	}
}

func TestAPI_CreateTransaction_Refused(t *testing.T) {
	cases := []struct {
		name    string
		body    any
		message string
	}{
		{"C2_AmountZero", entities.Input{Amount: 0, Type: entities.Expense}, "amount must be greater than 0"},
		{"C3_UnknownType", entities.Input{Amount: 5, Type: entities.Type("other")}, "type must be 'income' or 'expense'"},
		{"C4_NotJSON", "{{", "invalid json body"},
		{"C5_ExtraField", `{"amount":5,"type":"income","note":"","user_id":5}`, "invalid json body"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			_, token, _ := seedCallerAndOther(t)

			rec := do(t, testHandler, http.MethodPost, "/transactions", token, c.body)

			assertError(t, rec, http.StatusBadRequest, c.message)
			if n := countTransactions(t, 0); n != 0 {
				t.Errorf("transactions table has %d rows, want 0", n)
			}
		})
	}
}

// E1 and E2: the date is refused (the rest of the body is valid)
func TestAPI_CreateTransaction_DateRefused(t *testing.T) {
	cases := []struct{ name, date, message string }{
		{"E1_Missing", "", "date is required"},
		{"E2_NotARealDay", "2026-02-30", "date must be a real day in the form YYYY-MM-DD"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			_, token, _ := seedCallerAndOther(t)
			in := sampleTransactionInput()
			in.Date = c.date

			rec := do(t, testHandler, http.MethodPost, "/transactions", token, in)

			assertError(t, rec, http.StatusBadRequest, c.message)
			if n := countTransactions(t, 0); n != 0 {
				t.Errorf("transactions table has %d rows, want 0", n)
			}
		})
	}
}

// TestAPI List: 18 frames

// getPage sends GET (the status must be 200) and returns the page from the body.
func getPage(t *testing.T, token, path string) entities.Page[entities.Transaction] {
	t.Helper()
	rec := do(t, testHandler, http.MethodGet, path, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d (body: %s)", path, rec.Code, http.StatusOK, rec.Body.String())
	}
	return decode[entities.Page[entities.Transaction]](t, rec)
}

func TestAPI_ListTransactions_Empty(t *testing.T) { // L1
	resetTables(t)
	_, token, otherID := seedCallerAndOther(t)
	seedTransaction(t, otherID, sampleTransactionInput(), hoursAgo(1))

	rec := do(t, testHandler, http.MethodGet, "/transactions", token, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"items":[]`) {
		t.Errorf("body = %s, want items as [] (not null)", body)
	}
	got := decode[entities.Page[entities.Transaction]](t, rec)
	if got.Total != 0 || got.TotalPages != 0 || !got.IsFirst || !got.IsLast {
		t.Errorf("got %+v, want total 0, total_pages 0, first and last", got)
	}
}

func TestAPI_ListTransactions(t *testing.T) { // L2 x Y1, Y2
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	income, oldExpense, newExpense := seedListRows(t, callerID, otherID)

	cases := []struct {
		name string
		path string
		want []int64
	}{
		{"Y1_NoFilter", "/transactions", []int64{income, oldExpense, newExpense}}, // newest day first
		{"Y2_Income", "/transactions?type=income", []int64{income}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(t, testHandler, http.MethodGet, c.path, token, nil)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			page := decode[entities.Page[entities.Transaction]](t, rec)
			if got := ids(page.Items); !slices.Equal(got, c.want) {
				t.Errorf("ids = %v, want %v", got, c.want)
			}
			// the defaults, and the total counts the rows that match
			if page.Page != 1 || page.Size != 20 || page.Total != len(c.want) || page.TotalPages != 1 || !page.IsFirst || !page.IsLast {
				t.Errorf("page numbers = %+v, want page 1, size 20, total %d, 1 page, first and last", page, len(c.want))
			}
		})
	}
}

func TestAPI_ListTransactions_CategoryFilter(t *testing.T) { // L2 x X2
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	gym := seedCategory(t, callerID, entities.Expense, "Gym", false)
	inGym := sampleTransactionInput()
	inGym.CategoryID = gym
	gymRow := seedTransaction(t, callerID, inGym, hoursAgo(2))
	seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(1)) // "Other": must not appear
	seedTransaction(t, otherID, sampleTransactionInput(), hoursAgo(1))

	rec := do(t, testHandler, http.MethodGet, "/transactions?category_id="+strconv.FormatInt(gym, 10), token, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := ids(decode[entities.Page[entities.Transaction]](t, rec).Items); !slices.Equal(got, []int64{gymRow}) {
		t.Errorf("ids = %v, want %v", got, []int64{gymRow})
	}
}

func TestAPI_ListTransactions_BadCategoryID(t *testing.T) { // X3
	resetTables(t)
	_, token, _ := seedCallerAndOther(t)

	rec := do(t, testHandler, http.MethodGet, "/transactions?category_id=abc", token, nil)

	assertError(t, rec, http.StatusBadRequest, "invalid category_id")
}

func TestAPI_ListTransactions_UnknownType(t *testing.T) { // Y3
	resetTables(t)
	_, token, _ := seedCallerAndOther(t)

	rec := do(t, testHandler, http.MethodGet, "/transactions?type=bonus", token, nil)

	assertError(t, rec, http.StatusBadRequest, "type must be 'income' or 'expense'")
}

// P1: the second page of 5 rows, with the size 2
func TestAPI_ListTransactions_Paging(t *testing.T) { // P1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	var rows []int64 // newest day first
	for day := 5; day >= 1; day-- {
		rows = append(rows, seedRow(t, callerID, entities.Expense, "2026-03-0"+strconv.Itoa(day), 100, "", 0, hoursAgo(1)))
	}

	page := getPage(t, token, "/transactions?page=2&size=2")

	if got, want := ids(page.Items), rows[2:4]; !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
	if page.Page != 2 || page.Size != 2 || page.Total != 5 || page.TotalPages != 3 || page.IsFirst || page.IsLast {
		t.Errorf("page numbers = %+v, want page 2, size 2, total 5, 3 pages, not first, not last", page)
	}
}

// P2 to P5, S2, S3, D2, D3, W2: a bad query value is a 400 with the message
func TestAPI_ListTransactions_BadQuery(t *testing.T) {
	cases := []struct{ name, query, message string }{
		{"P2_PageNotANumber", "page=abc", "invalid page"},
		{"P3_SizeNotANumber", "size=abc", "invalid size"},
		{"P4_SizeTooLarge", "size=101", "size must be between 1 and 100"},
		{"P5_PageZero", "page=0", "page must be between 1 and 1000000"},
		{"S2_UnknownSort", "sort=name", "sort must be 'date' or 'amount'"},
		{"S3_UnknownOrder", "order=up", "order must be 'asc' or 'desc'"},
		{"D2_FromNotADay", "from=2026-1-5", "from must be a real day in the form YYYY-MM-DD"},
		{"D3_FromAfterTo", "from=2026-02-01&to=2026-01-01", "from must not be after to"},
		{"W2_KeywordTooLong", "keyword=" + strings.Repeat("a", 101), "keyword must be at most 100 characters"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			_, token, _ := seedCallerAndOther(t)

			rec := do(t, testHandler, http.MethodGet, "/transactions?"+c.query, token, nil)

			assertError(t, rec, http.StatusBadRequest, c.message)
		})
	}
}

func TestAPI_ListTransactions_SortByAmount(t *testing.T) { // S1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	big := seedRow(t, callerID, entities.Expense, "2026-03-01", 300, "", 0, hoursAgo(1))
	small := seedRow(t, callerID, entities.Expense, "2026-03-02", 100, "", 0, hoursAgo(1))
	middle := seedRow(t, callerID, entities.Expense, "2026-03-03", 200, "", 0, hoursAgo(1))

	page := getPage(t, token, "/transactions?sort=amount&order=asc")

	if got, want := ids(page.Items), []int64{small, middle, big}; !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func TestAPI_ListTransactions_DateRange(t *testing.T) { // D1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	seedRow(t, callerID, entities.Expense, "2026-01-03", 100, "", 0, hoursAgo(1))
	jan15 := seedRow(t, callerID, entities.Expense, "2026-01-15", 100, "", 0, hoursAgo(1))
	jan31 := seedRow(t, callerID, entities.Expense, "2026-01-31", 100, "", 0, hoursAgo(1))
	seedRow(t, callerID, entities.Expense, "2026-02-01", 100, "", 0, hoursAgo(1))

	page := getPage(t, token, "/transactions?from=2026-01-15&to=2026-01-31")

	if got, want := ids(page.Items), []int64{jan31, jan15}; !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
	if page.Total != 2 {
		t.Errorf("total = %d, want 2", page.Total)
	}
}

func TestAPI_ListTransactions_Keyword(t *testing.T) { // W1
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	taxi := seedRow(t, callerID, entities.Expense, "2026-03-01", 100, "Taxi to airport", 0, hoursAgo(1))
	seedRow(t, callerID, entities.Expense, "2026-03-02", 100, "lunch", 0, hoursAgo(1))
	seedRow(t, otherID, entities.Expense, "2026-03-01", 100, "taxi", 0, hoursAgo(1)) // another user: never found

	page := getPage(t, token, "/transactions?keyword=taxi")

	if got, want := ids(page.Items), []int64{taxi}; !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
	if page.Total != 1 {
		t.Errorf("total = %d, want 1", page.Total)
	}
}

// TestAPI Get: 5 frames

func TestAPI_GetTransaction_Own(t *testing.T) { // I1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(1))

	rec := do(t, testHandler, http.MethodGet, idPath(id), token, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	assertSameTransaction(t, decode[entities.Transaction](t, rec), storedTransaction(t, id))
}

func TestAPI_GetTransaction_Refused(t *testing.T) {
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	lastID := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(2))
	otherRowID := seedTransaction(t, otherID, sampleTransactionInput(), hoursAgo(1))
	cases := append(badIDCases(otherRowID, lastID), badIDCase{"ZeroID", "0", http.StatusBadRequest, "invalid id"})

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { // I2, I3, I4, I5
			rec := do(t, testHandler, http.MethodGet, "/transactions/"+c.id, token, nil)

			assertError(t, rec, c.status, c.message)
		})
	}
}

// TestAPI Update: 7 frames

func TestAPI_UpdateTransaction_Valid(t *testing.T) { // J1 x K1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(2))
	in := entities.Input{Amount: 999, Type: entities.Income, Date: "2026-04-01", Note: "changed", CategoryID: otherIncomeID}

	rec := do(t, testHandler, http.MethodPut, idPath(id), token, in)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	got := decode[entities.Transaction](t, rec)
	if got.ID != id || got.Amount != in.Amount || got.Type != in.Type || got.Date != in.Date || got.Note != in.Note {
		t.Errorf("response %+v, want id %d with the fields of %+v", got, id, in)
	}
	assertSameTransaction(t, got, storedTransaction(t, id)) // the table has the same values
}

func TestAPI_UpdateTransaction_KeepsArchivedCategory(t *testing.T) { // J1 x K3
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	old := seedCategory(t, callerID, entities.Expense, "Old", true) // already archived
	in := sampleTransactionInput()
	in.CategoryID = old
	id := seedTransaction(t, callerID, in, hoursAgo(1))
	in.Note = "Fixed note"

	rec := do(t, testHandler, http.MethodPut, idPath(id), token, in)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	got := decode[entities.Transaction](t, rec)
	if got.Note != "Fixed note" {
		t.Errorf("Note = %q, want %q", got.Note, "Fixed note")
	}
	if want := (entities.CategoryRef{ID: old, Name: "Old", IsArchived: true}); got.Category != want {
		t.Errorf("Category = %+v, want %+v", got.Category, want)
	}
}

func TestAPI_UpdateTransaction_AmountZero(t *testing.T) { // J1 x K2
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(1))
	before := storedTransaction(t, id)
	in := sampleTransactionInput()
	in.Note, in.Amount = "Should not be saved", 0

	rec := do(t, testHandler, http.MethodPut, idPath(id), token, in)

	assertError(t, rec, http.StatusBadRequest, "amount must be greater than 0")
	if after := storedTransaction(t, id); after != before {
		t.Errorf("row changed: %+v, want %+v", after, before)
	}
}

func TestAPI_UpdateTransaction_DateMissing(t *testing.T) { // J1 x K4
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(1))
	before := storedTransaction(t, id)
	in := sampleTransactionInput()
	in.Note, in.Date = "Should not be saved", ""

	rec := do(t, testHandler, http.MethodPut, idPath(id), token, in)

	assertError(t, rec, http.StatusBadRequest, "date is required")
	if after := storedTransaction(t, id); after != before {
		t.Errorf("row changed: %+v, want %+v", after, before)
	}
}

func TestAPI_UpdateTransaction_Refused(t *testing.T) {
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	lastID := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(2))
	otherRowID := seedTransaction(t, otherID, sampleTransactionInput(), hoursAgo(1))
	otherBefore := storedTransaction(t, otherRowID)
	in := entities.Input{Amount: 1, Type: entities.Income, Date: "2026-04-01", Note: "mine now", CategoryID: otherIncomeID}

	for _, c := range badIDCases(otherRowID, lastID) {
		t.Run(c.name, func(t *testing.T) { // J2, J3, J4
			rec := do(t, testHandler, http.MethodPut, "/transactions/"+c.id, token, in)

			assertError(t, rec, c.status, c.message)
			if after := storedTransaction(t, otherRowID); after != otherBefore {
				t.Errorf("the other user's transaction changed: %+v, want %+v", after, otherBefore)
			}
		})
	}
}

// TestAPI Delete: 4 frames

func TestAPI_DeleteTransaction_Own(t *testing.T) { // D1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(1))

	rec := do(t, testHandler, http.MethodDelete, idPath(id), token, nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	rec = do(t, testHandler, http.MethodGet, idPath(id), token, nil)
	assertError(t, rec, http.StatusNotFound, "transaction not found")
}

func TestAPI_DeleteTransaction_Refused(t *testing.T) {
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	lastID := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(2))
	otherRowID := seedTransaction(t, otherID, sampleTransactionInput(), hoursAgo(1))

	for _, c := range badIDCases(otherRowID, lastID) {
		t.Run(c.name, func(t *testing.T) { // D2, D3, D4
			rec := do(t, testHandler, http.MethodDelete, "/transactions/"+c.id, token, nil)

			assertError(t, rec, c.status, c.message)
			if n := countTransactions(t, 0); n != 2 {
				t.Errorf("transactions table has %d rows, want 2 (nothing deleted)", n)
			}
		})
	}
}

// TestAPI Summary: 6 frames

func TestAPI_Summary(t *testing.T) {
	cases := []struct {
		name string
		seed func(t *testing.T, callerID, otherID int64)
		want entities.Summary
	}{
		{"Z1_NoTransactions", func(t *testing.T, callerID, otherID int64) {
			seedAmount(t, otherID, entities.Income, 500)
		}, entities.Summary{ByCategory: []entities.CategoryTotal{}}},
		{"Z2_IncomeAndExpenseWithAnotherUser", func(t *testing.T, callerID, otherID int64) {
			seedAmount(t, callerID, entities.Income, 1000)
			seedAmount(t, callerID, entities.Income, 200)
			seedAmount(t, callerID, entities.Expense, 30)
			seedAmount(t, callerID, entities.Expense, 4)
			seedAmount(t, otherID, entities.Income, 70000)
			seedAmount(t, otherID, entities.Expense, 8000)
		}, entities.Summary{TotalIncome: 1200, TotalExpense: 34, Balance: 1166, ByCategory: []entities.CategoryTotal{
			{ID: otherIncomeID, Name: "Other", Type: entities.Income, Total: 1200, Count: 2},
			{ID: otherExpenseID, Name: "Other", Type: entities.Expense, Total: 34, Count: 2},
		}}},
		{"Z3_ExpenseMoreThanIncome", func(t *testing.T, callerID, otherID int64) {
			seedAmount(t, callerID, entities.Income, 100)
			seedAmount(t, callerID, entities.Expense, 250)
		}, entities.Summary{TotalIncome: 100, TotalExpense: 250, Balance: -150, ByCategory: []entities.CategoryTotal{
			{ID: otherExpenseID, Name: "Other", Type: entities.Expense, Total: 250, Count: 1},
			{ID: otherIncomeID, Name: "Other", Type: entities.Income, Total: 100, Count: 1},
		}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			callerID, token, otherID := seedCallerAndOther(t)
			c.seed(t, callerID, otherID)

			rec := do(t, testHandler, http.MethodGet, "/transactions/summary", token, nil)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			if got := decode[entities.Summary](t, rec); !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAPI_Summary_DateRange(t *testing.T) { // R1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	seedRow(t, callerID, entities.Expense, "2026-01-03", 10, "", 0, hoursAgo(1))
	seedRow(t, callerID, entities.Expense, "2026-01-15", 20, "", 0, hoursAgo(1))
	seedRow(t, callerID, entities.Expense, "2026-01-31", 30, "", 0, hoursAgo(1))
	seedRow(t, callerID, entities.Expense, "2026-02-01", 40, "", 0, hoursAgo(1))

	rec := do(t, testHandler, http.MethodGet, "/transactions/summary?from=2026-01-15&to=2026-01-31", token, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	want := entities.Summary{TotalExpense: 50, Balance: -50, ByCategory: []entities.CategoryTotal{
		{ID: otherExpenseID, Name: "Other", Type: entities.Expense, Total: 50, Count: 2},
	}}
	if got := decode[entities.Summary](t, rec); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// R2 and R3: a bad date range is a 400 with the message
func TestAPI_Summary_BadDateRange(t *testing.T) {
	cases := []struct{ name, query, message string }{
		{"R2_FromNotADay", "from=2026-1-5", "from must be a real day in the form YYYY-MM-DD"},
		{"R3_FromAfterTo", "from=2026-02-01&to=2026-01-01", "from must not be after to"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			_, token, _ := seedCallerAndOther(t)

			rec := do(t, testHandler, http.MethodGet, "/transactions/summary?"+c.query, token, nil)

			assertError(t, rec, http.StatusBadRequest, c.message)
		})
	}
}
