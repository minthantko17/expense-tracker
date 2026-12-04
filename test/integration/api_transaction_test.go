//go:build integration

package integration

import (
	"net/http"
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
	if got.ID != want.ID || got.Title != want.Title || got.Amount != want.Amount || got.Type != want.Type || got.Note != want.Note {
		t.Errorf("got %+v, want %+v", got, want)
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

// TestAPI Create: 5 frames

func TestAPI_CreateTransaction_Valid(t *testing.T) { // C1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	in := entities.Input{Title: "Salary", Amount: 1234, Type: entities.Income, Note: "december"}

	rec := do(t, testHandler, http.MethodPost, "/transactions", token, in)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	got := decode[entities.Transaction](t, rec)
	if got.ID <= 0 || got.Title != in.Title || got.Amount != in.Amount || got.Type != in.Type || got.Note != in.Note {
		t.Errorf("got %+v, want an id and the fields of %+v", got, in)
	}
	if n := countTransactions(t, callerID); n != 1 {
		t.Errorf("the caller has %d transactions, want 1 (the owner is the caller)", n)
	}
}

func TestAPI_CreateTransaction_Refused(t *testing.T) {
	cases := []struct {
		name    string
		body    any
		message string
	}{
		{"C2_AmountZero", entities.Input{Title: "Lunch", Amount: 0, Type: entities.Expense}, "amount must be greater than 0"},
		{"C3_UnknownType", entities.Input{Title: "Lunch", Amount: 5, Type: entities.Type("other")}, "type must be 'income' or 'expense'"},
		{"C4_NotJSON", "{{", "invalid json body"},
		{"C5_ExtraField", `{"title":"Lunch","amount":5,"type":"income","note":"","user_id":5}`, "invalid json body"},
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

// TestAPI List: 4 frames

func TestAPI_ListTransactions_Empty(t *testing.T) { // L1
	resetTables(t)
	_, token, otherID := seedCallerAndOther(t)
	seedTransaction(t, otherID, sampleTransactionInput(), hoursAgo(1))

	rec := do(t, testHandler, http.MethodGet, "/transactions", token, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := strings.TrimSpace(rec.Body.String()); body != "[]" {
		t.Errorf("body = %s, want []", body)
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
		{"Y1_NoFilter", "/transactions", []int64{newExpense, oldExpense, income}}, // newest first
		{"Y2_Income", "/transactions?type=income", []int64{income}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := do(t, testHandler, http.MethodGet, c.path, token, nil)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
			}
			got := ids(decode[[]entities.Transaction](t, rec))
			if !slices.Equal(got, c.want) {
				t.Errorf("ids = %v, want %v", got, c.want)
			}
		})
	}
}

func TestAPI_ListTransactions_UnknownType(t *testing.T) { // Y3
	resetTables(t)
	_, token, _ := seedCallerAndOther(t)

	rec := do(t, testHandler, http.MethodGet, "/transactions?type=bonus", token, nil)

	assertError(t, rec, http.StatusBadRequest, "type must be 'income' or 'expense'")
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

// TestAPI Update: 5 frames

func TestAPI_UpdateTransaction_Valid(t *testing.T) { // J1 x K1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(2))
	in := entities.Input{Title: "Salary", Amount: 999, Type: entities.Income, Note: "changed"}

	rec := do(t, testHandler, http.MethodPut, idPath(id), token, in)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	got := decode[entities.Transaction](t, rec)
	if got.ID != id || got.Title != in.Title || got.Amount != in.Amount || got.Type != in.Type || got.Note != in.Note {
		t.Errorf("response %+v, want id %d with the fields of %+v", got, id, in)
	}
	assertSameTransaction(t, got, storedTransaction(t, id)) // the table has the same values
}

func TestAPI_UpdateTransaction_AmountZero(t *testing.T) { // J1 x K2
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedTransaction(t, callerID, sampleTransactionInput(), hoursAgo(1))
	before := storedTransaction(t, id)
	in := sampleTransactionInput()
	in.Title, in.Amount = "Should not be saved", 0

	rec := do(t, testHandler, http.MethodPut, idPath(id), token, in)

	assertError(t, rec, http.StatusBadRequest, "amount must be greater than 0")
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
	in := entities.Input{Title: "Hijacked", Amount: 1, Type: entities.Income, Note: "mine now"}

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

// TestAPI Summary: 3 frames

func TestAPI_Summary(t *testing.T) {
	cases := []struct {
		name string
		seed func(t *testing.T, callerID, otherID int64)
		want entities.Summary
	}{
		{"Z1_NoTransactions", func(t *testing.T, callerID, otherID int64) {
			seedAmount(t, otherID, entities.Income, 500)
		}, entities.Summary{}},
		{"Z2_IncomeAndExpenseWithAnotherUser", func(t *testing.T, callerID, otherID int64) {
			seedAmount(t, callerID, entities.Income, 1000)
			seedAmount(t, callerID, entities.Income, 200)
			seedAmount(t, callerID, entities.Expense, 30)
			seedAmount(t, callerID, entities.Expense, 4)
			seedAmount(t, otherID, entities.Income, 70000)
			seedAmount(t, otherID, entities.Expense, 8000)
		}, entities.Summary{TotalIncome: 1200, TotalExpense: 34, Balance: 1166}},
		{"Z3_ExpenseMoreThanIncome", func(t *testing.T, callerID, otherID int64) {
			seedAmount(t, callerID, entities.Income, 100)
			seedAmount(t, callerID, entities.Expense, 250)
		}, entities.Summary{TotalIncome: 100, TotalExpense: 250, Balance: -150}},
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
			if got := decode[entities.Summary](t, rec); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
