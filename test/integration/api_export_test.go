//go:build integration

package integration

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"
)

// TSL: test-spec/integration/api.tsl.md, section 2.20 (18 frames). The guard frame Q12 is in api_guard_test.go.

const (
	bomText   = "\xEF\xBB\xBF"
	csvHeader = "date,type,category,amount,note"
)

// Sends GET /transactions/export?query and returns the response. The status must be 200.
func getExport(t *testing.T, token, query string) *httptest.ResponseRecorder {
	t.Helper()
	path := "/transactions/export"
	if query != "" {
		path += "?" + query
	}
	rec := do(t, testHandler, http.MethodGet, path, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d (body: %s)", path, rec.Code, http.StatusOK, rec.Body.String())
	}
	return rec
}

// Checks the headers and the BOM of a CSV response, and returns the lines (the header row first).
func readExport(t *testing.T, rec *httptest.ResponseRecorder) [][]string {
	t.Helper()
	h := rec.Header()
	if got := h.Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/csv; charset=utf-8", got)
	}
	if got := h.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	cd := h.Get("Content-Disposition")
	const prefix, suffix = `attachment; filename="transactions-`, `.csv"`
	if !strings.HasPrefix(cd, prefix) || !strings.HasSuffix(cd, suffix) {
		t.Errorf("Content-Disposition = %q, want attachment with a transactions-<date>.csv name", cd)
	} else if _, err := time.Parse(entities.DateLayout, strings.TrimSuffix(strings.TrimPrefix(cd, prefix), suffix)); err != nil {
		t.Errorf("the file name has no date: %q", cd)
	}

	body := rec.Body.String()
	if !strings.HasPrefix(body, bomText) {
		t.Fatalf("body does not start with the UTF-8 BOM: %q", body)
	}
	lines, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, bomText))).ReadAll()
	if err != nil {
		t.Fatalf("body is not valid csv: %v\n%s", err, body)
	}
	if len(lines) == 0 || strings.Join(lines[0], ",") != csvHeader {
		t.Fatalf("first line = %q, want the header row %q", lines, csvHeader)
	}
	return lines
}

// The column of the lines (without the header row)
func column(lines [][]string, index int) []string {
	out := []string{}
	for _, l := range lines[1:] {
		out = append(out, l[index])
	}
	return out
}

type exportDataset struct {
	token string
	gym   int64
}

// The caller's rows (newest day first: lunch, fee, taxi, salary), and a "taxi" row of another user.
//
//	salary  income  2026-01-15  50.00  "salary"           Other
//	taxi    expense 2026-01-20   3.00  "Taxi to airport"  Other
//	fee     expense 2026-01-31   2.00  "monthly fee"      Gym
//	lunch   expense 2026-02-10   1.00  "lunch"            Other
func seedExportDataset(t *testing.T) exportDataset {
	t.Helper()
	callerID, token, otherID := seedCallerAndOther(t)
	gym := seedCategory(t, callerID, entities.Expense, "Gym", false)
	seedRow(t, callerID, entities.Income, "2026-01-15", 5000, "salary", 0, hoursAgo(4))
	seedRow(t, callerID, entities.Expense, "2026-01-20", 300, "Taxi to airport", 0, hoursAgo(3))
	seedRow(t, callerID, entities.Expense, "2026-01-31", 200, "monthly fee", gym, hoursAgo(2))
	seedRow(t, callerID, entities.Expense, "2026-02-10", 100, "lunch", 0, hoursAgo(1))
	seedRow(t, otherID, entities.Expense, "2026-01-20", 100, "taxi", 0, hoursAgo(1)) // another user: never in the file
	return exportDataset{token: token, gym: gym}
}

func TestAPI_ExportTransactions_Empty(t *testing.T) { // L1
	resetTables(t)
	_, token, otherID := seedCallerAndOther(t)
	seedTransaction(t, otherID, sampleTransactionInput(), hoursAgo(1))

	lines := readExport(t, getExport(t, token, ""))

	if len(lines) != 1 {
		t.Errorf("got %d lines, want the header row only: %q", len(lines), lines)
	}
}

func TestAPI_ExportTransactions_File(t *testing.T) { // L2 x Y1
	resetTables(t)
	d := seedExportDataset(t)

	lines := readExport(t, getExport(t, d.token, ""))

	want := [][]string{
		{"2026-02-10", "expense", "Other", "1.00", "lunch"},
		{"2026-01-31", "expense", "Gym", "2.00", "monthly fee"},
		{"2026-01-20", "expense", "Other", "3.00", "Taxi to airport"},
		{"2026-01-15", "income", "Other", "50.00", "salary"},
	}
	if len(lines)-1 != len(want) {
		t.Fatalf("got %d data lines, want %d: %q", len(lines)-1, len(want), lines)
	}
	for i, w := range want {
		if strings.Join(lines[i+1], "|") != strings.Join(w, "|") {
			t.Errorf("line %d = %q, want %q", i+1, lines[i+1], w)
		}
	}
}

func TestAPI_ExportTransactions_SpecialText(t *testing.T) { // L3
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	evil := seedCategory(t, callerID, entities.Expense, "=HYPERLINK(\"x\")", false)
	seedRow(t, callerID, entities.Expense, "2026-03-01", 100, "မြန်မာ ကော်ဖီ", 0, hoursAgo(5))
	seedRow(t, callerID, entities.Expense, "2026-03-02", 100, "lunch, with \"team\"\nsecond line", 0, hoursAgo(4))
	seedRow(t, callerID, entities.Expense, "2026-03-03", 100, "=SUM(1+1)", evil, hoursAgo(3))

	lines := readExport(t, getExport(t, token, "sort=date&order=asc"))

	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4: %q", len(lines), lines)
	}
	if got := lines[1][4]; got != "မြန်မာ ကော်ဖီ" {
		t.Errorf("Burmese note = %q", got)
	}
	if got := lines[2][4]; got != "lunch, with \"team\"\nsecond line" {
		t.Errorf("note with comma, quote and line break = %q", got)
	}
	if got := lines[3][4]; got != "'=SUM(1+1)" {
		t.Errorf("note that starts with = is %q, want a ' in front", got)
	}
	if got := lines[3][2]; got != "'=HYPERLINK(\"x\")" {
		t.Errorf("category that starts with = is %q, want a ' in front", got)
	}
}

// Y2, X2, P1, S1, D1, W1: each filter reaches the query. The caller's notes, in the expected order.
func TestAPI_ExportTransactions_Filters(t *testing.T) {
	resetTables(t)
	d := seedExportDataset(t)

	cases := []struct {
		name  string
		query string
		want  []string // the notes
	}{
		{"Y2_Income", "type=income", []string{"salary"}},
		{"X2_Category", "category_id=" + strconv.FormatInt(d.gym, 10), []string{"monthly fee"}},
		{"P1_PageAndSizeAreIgnored", "page=0&size=1", []string{"lunch", "monthly fee", "Taxi to airport", "salary"}},
		{"S1_AmountAsc", "sort=amount&order=asc", []string{"lunch", "monthly fee", "Taxi to airport", "salary"}},
		{"D1_FromAndTo", "from=2026-01-15&to=2026-01-31", []string{"monthly fee", "Taxi to airport", "salary"}},
		{"W1_Keyword", "keyword=TAXI", []string{"Taxi to airport"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines := readExport(t, getExport(t, d.token, c.query))

			if got := column(lines, 4); !slices.Equal(got, c.want) {
				t.Errorf("notes = %q, want %q", got, c.want)
			}
		})
	}
}

// Y3, X3, S2, S3, D2, D3, W2: a bad query value is a 400 with the message, and no file is started.
func TestAPI_ExportTransactions_BadQuery(t *testing.T) {
	cases := []struct{ name, query, message string }{
		{"Y3_UnknownType", "type=bonus", "type must be 'income' or 'expense'"},
		{"X3_CategoryNotANumber", "category_id=abc", "invalid category_id"},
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

			rec := do(t, testHandler, http.MethodGet, "/transactions/export?"+c.query, token, nil)

			assertError(t, rec, http.StatusBadRequest, c.message) // also checks that Content-Type is JSON
		})
	}
}

// Adds n expense rows for the user with one SQL statement (adding them one by one would be too slow).
func seedManyRows(t *testing.T, userID int64, n int) {
	t.Helper()
	ctx := context.Background()
	conn, err := testDB.Conn(ctx) // the SET below is for this connection only
	if err != nil {
		t.Fatalf("seed many rows: %v", err)
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`SET SESSION cte_max_recursion_depth = %d`, n+10)); err != nil {
		t.Fatalf("seed many rows: %v", err)
	}
	_, err = conn.ExecContext(ctx,
		"INSERT INTO transactions (user_id, category_id, amount, type, `date`, note) "+
			fmt.Sprintf("WITH RECURSIVE seq(n) AS (SELECT 1 UNION ALL SELECT n+1 FROM seq WHERE n < %d) ", n)+
			"SELECT ?, ?, n, 'expense', DATE_ADD('2020-01-01', INTERVAL n % 1000 DAY), CONCAT('row ', n) FROM seq",
		userID, otherExpenseID,
	)
	if err != nil {
		t.Fatalf("seed many rows: %v", err)
	}
}

// M1: the heaviest export test (about 3 seconds): 100,001 rows are added.
func TestAPI_ExportTransactions_RowLimit(t *testing.T) { // M1
	if testing.Short() {
		t.Skip("adds 100,001 rows")
	}
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	seedManyRows(t, callerID, 100_001)

	rec := do(t, testHandler, http.MethodGet, "/transactions/export", token, nil)
	assertError(t, rec, http.StatusBadRequest, "too many rows to export (max 100000), narrow the filters")

	if _, err := testDB.Exec(`DELETE FROM transactions WHERE user_id = ? AND amount = 100001`, callerID); err != nil {
		t.Fatalf("delete one row: %v", err)
	}
	lines := readExport(t, getExport(t, token, ""))
	if len(lines)-1 != 100_000 {
		t.Errorf("got %d data lines, want 100000", len(lines)-1)
	}
}

// A response writer that accepts `limit` bytes and then fails every write (a client that went away)
type cutOffWriter struct {
	http.ResponseWriter
	limit, written int
}

func (w *cutOffWriter) Write(p []byte) (int, error) {
	if w.written+len(p) > w.limit {
		return 0, errors.New("client gone")
	}
	w.written += len(p)
	return w.ResponseWriter.Write(p)
}

func TestAPI_ExportTransactions_ConnectionFailsMidFile(t *testing.T) { // N1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	seedManyRows(t, callerID, 300) // enough to fill the CSV buffer (about 4 KB)
	req := httptest.NewRequest(http.MethodGet, "/transactions/export", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := &cutOffWriter{ResponseWriter: httptest.NewRecorder(), limit: len(bomText)}

	var recovered any
	func() {
		defer func() { recovered = recover() }()
		testHandler.ServeHTTP(w, req)
	}()

	if err, ok := recovered.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
		t.Errorf("recovered %v, want a panic with http.ErrAbortHandler", recovered)
	}
}
