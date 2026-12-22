package gateways

import (
	"encoding/csv"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"expense-tracker/internal/domain/entities"
)

// TSL: test-spec/unit/export.tsl.md (24 frames)

// Frames E1 to E10
func TestCSVSafe(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{name: "E1 normal text", in: "lunch", want: "lunch"},
		{name: "E2 empty string", in: "", want: ""},
		{name: "E3 starts with =", in: "=SUM(1+1)", want: "'=SUM(1+1)"},
		{name: "E4 starts with +", in: "+1 plus", want: "'+1 plus"},
		{name: "E5 starts with -", in: "-5", want: "'-5"},
		{name: "E6 starts with @", in: "@cmd", want: "'@cmd"},
		{name: "E7 starts with a tab", in: "\tx", want: "'\tx"},
		{name: "E8 starts with a carriage return", in: "\rx", want: "'\rx"},
		{name: "E9 special character in the middle", in: "a=b+c", want: "a=b+c"},
		{name: "E10 non-English text", in: "မြန်မာ ကော်ဖီ", want: "မြန်မာ ကော်ဖီ"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := csvSafe(tc.in); got != tc.want {
				t.Errorf("csvSafe(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// Frames A1 to A8
func TestFormatAmount(t *testing.T) {
	tests := []struct {
		name  string
		cents int64
		want  string
	}{
		{name: "A1 zero", cents: 0, want: "0.00"},
		{name: "A2 less than one unit", cents: 5, want: "0.05"},
		{name: "A3 99", cents: 99, want: "0.99"},
		{name: "A4 exactly one unit", cents: 100, want: "1.00"},
		{name: "A5 typical", cents: 1250, want: "12.50"},
		{name: "A6 largest int64", cents: 9223372036854775807, want: "92233720368547758.07"},
		{name: "A7 negative", cents: -1250, want: "-12.50"},
		{name: "A8 negative, less than one unit", cents: -5, want: "-0.05"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatAmount(tc.cents); got != tc.want {
				t.Errorf("formatAmount(%d) = %q, want %q", tc.cents, got, tc.want)
			}
		})
	}
}

// --- csvExport ---

const bom = "\xEF\xBB\xBF"

func sampleRow(id int64) entities.Transaction {
	return entities.Transaction{
		ID: id, Amount: 1250, Type: entities.Expense, Date: "2026-03-01", Note: "lunch",
		Category: entities.CategoryRef{ID: 1, Name: "Food"},
	}
}

// Reads the CSV body (without the BOM) into lines of values
func readCSV(t *testing.T, body string) [][]string {
	t.Helper()
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(body, bom))).ReadAll()
	if err != nil {
		t.Fatalf("body is not valid csv: %v\n%s", err, body)
	}
	return records
}

// Checks the response headers and the BOM that every started file has
func checkFileStart(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	h := rec.Header()
	if got := h.Get("Content-Type"); got != "text/csv; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := h.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	cd := h.Get("Content-Disposition")
	const prefix, suffix = `attachment; filename="transactions-`, `.csv"`
	if !strings.HasPrefix(cd, prefix) || !strings.HasSuffix(cd, suffix) {
		t.Fatalf("Content-Disposition = %q", cd)
	}
	if _, err := time.Parse(entities.DateLayout, strings.TrimSuffix(strings.TrimPrefix(cd, prefix), suffix)); err != nil {
		t.Errorf("the file name has no date: %q", cd)
	}
	if !strings.HasPrefix(rec.Body.String(), bom) {
		t.Errorf("body does not start with the UTF-8 BOM")
	}
}

// Frame X1
func TestCSVExport_TwoRows(t *testing.T) {
	rec := httptest.NewRecorder()
	e := newCSVExport(rec)
	if e.isStarted() {
		t.Fatal("started before the first row")
	}

	first, second := sampleRow(1), sampleRow(2)
	second.Date, second.Category.Name, second.Amount = "2026-03-02", "Travel", 5
	for _, tx := range []entities.Transaction{first, second} {
		if err := e.add(tx); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	if err := e.finish(); err != nil {
		t.Fatalf("finish: %v", err)
	}

	if !e.isStarted() {
		t.Error("not started after rows")
	}
	checkFileStart(t, rec)
	got := readCSV(t, rec.Body.String())
	want := [][]string{
		{"date", "type", "category", "amount", "note"},
		{"2026-03-01", "expense", "Food", "12.50", "lunch"},
		{"2026-03-02", "expense", "Travel", "0.05", "lunch"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if strings.Join(got[i], "|") != strings.Join(want[i], "|") {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

// Frame X2
func TestCSVExport_NoRowsGivesHeaderOnly(t *testing.T) {
	rec := httptest.NewRecorder()
	e := newCSVExport(rec)

	if err := e.finish(); err != nil {
		t.Fatalf("finish: %v", err)
	}

	if !e.isStarted() {
		t.Error("not started after finish")
	}
	checkFileStart(t, rec)
	got := readCSV(t, rec.Body.String())
	if len(got) != 1 || strings.Join(got[0], ",") != "date,type,category,amount,note" {
		t.Errorf("got %q, want the header row only", got)
	}
}

// Frame X3
func TestCSVExport_SpecialCharactersReadBackSame(t *testing.T) {
	rec := httptest.NewRecorder()
	e := newCSVExport(rec)
	tx := sampleRow(1)
	tx.Note = "lunch, with \"team\"\nsecond line"
	tx.Category.Name = "=HYPERLINK(\"x\")"
	tx.Amount = 100

	if err := e.add(tx); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := e.finish(); err != nil {
		t.Fatalf("finish: %v", err)
	}

	got := readCSV(t, rec.Body.String())
	if len(got) != 2 {
		t.Fatalf("got %d lines, want 2: %q", len(got), got)
	}
	row := got[1]
	if row[2] != "'=HYPERLINK(\"x\")" || row[3] != "1.00" || row[4] != "lunch, with \"team\"\nsecond line" {
		t.Errorf("row = %q", row)
	}
}

// Frame X4
func TestCSVExport_FlushesEvery1000Rows(t *testing.T) {
	rec := httptest.NewRecorder()
	e := newCSVExport(rec)

	for i := 1; i <= exportFlushEvery-1; i++ {
		if err := e.add(sampleRow(int64(i))); err != nil {
			t.Fatalf("add %d: %v", i, err)
		}
	}
	if rec.Flushed {
		t.Fatal("flushed before the 1000th row")
	}

	if err := e.add(sampleRow(exportFlushEvery)); err != nil {
		t.Fatalf("add %d: %v", exportFlushEvery, err)
	}
	if !rec.Flushed {
		t.Error("not flushed after the 1000th row")
	}
	if got := len(readCSV(t, rec.Body.String())); got != exportFlushEvery+1 { // + header row
		t.Errorf("lines after the flush = %d, want %d", got, exportFlushEvery+1)
	}
}

// A response writer that accepts `limit` bytes and then fails every write (a client that went away)
type failingWriter struct {
	http.ResponseWriter
	limit, written int
}

func (f *failingWriter) Write(p []byte) (int, error) {
	if f.written+len(p) > f.limit {
		return 0, errors.New("client gone")
	}
	f.written += len(p)
	return f.ResponseWriter.Write(p)
}

// Frame X5
func TestCSVExport_BOMWriteFails(t *testing.T) {
	e := newCSVExport(&failingWriter{ResponseWriter: httptest.NewRecorder(), limit: 0})

	err := e.add(sampleRow(1))

	if err == nil {
		t.Fatal("expected an error")
	}
	if e.isStarted() {
		t.Error("isStarted() = true, want false (nothing was sent, so a normal error response is still possible)")
	}
}

// Frame X6
func TestCSVExport_LaterWriteFails(t *testing.T) {
	// room for the 3 BOM bytes only: the rows wait in the csv buffer (about 4 KB), and the first write after that fails
	e := newCSVExport(&failingWriter{ResponseWriter: httptest.NewRecorder(), limit: len(bom)})

	var err error
	for i := 1; i <= exportFlushEvery && err == nil; i++ {
		err = e.add(sampleRow(int64(i)))
	}

	if err == nil {
		t.Fatal("expected an error before the end of 1000 rows")
	}
	if !e.isStarted() {
		t.Error("isStarted() = false, want true (part of the file was already sent)")
	}
}
