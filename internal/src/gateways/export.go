package gateways

import (
	"encoding/csv"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"expense-tracker/internal/domain/entities"
)

const exportFlushEvery = 1000 // send to client after this row amount

// A UTF-8 byte order mark. Excel needs it to show non-English text correctly.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

var exportHeader = []string{"date", "type", "category", "amount", "note"}

// --- HTTP part ---

func (g *Gateway) exportTransactions(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	// filters
	q := r.URL.Query()
	filter := entities.ExportFilter{
		Type:    entities.Type(q.Get("type")),
		From:    q.Get("from"),
		To:      q.Get("to"),
		Keyword: q.Get("keyword"),
		Sort:    entities.SortField(q.Get("sort")),
		Order:   entities.SortOrder(q.Get("order")),
	}
	if v := q.Get("category_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, &entities.ValidationError{Message: "invalid category_id"})
			return
		}
		filter.CategoryID = id
	}

	file := newCSVExport(w)
	err := g.transactionService.Export(r.Context(), userID, filter, file.add)
	if err == nil {
		err = file.finish()
	}

	if err != nil {
		if !file.isStarted() {
			writeError(w, err) // nothing was sent yet - normal error res
			return
		}
		// Some part of file is already sent, so status can not change.
		// Abort the connection so the client sees failed download
		log.Printf("export stopped after %d rows: %v", file.rows, err)
		panic(http.ErrAbortHandler)
	}
}

// --- CSV part to write the file into the response ---

type csvExport struct {
	w    http.ResponseWriter
	rc   *http.ResponseController
	out  *csv.Writer // nil until the file has been started
	rows int
}

func newCSVExport(w http.ResponseWriter) *csvExport {
	return &csvExport{w: w, rc: http.NewResponseController(w)}
}

func (e *csvExport) isStarted() bool {
	return e.out != nil
}

// Sends the headers, the BOM and the header row
func (e *csvExport) begin() error {
	h := e.w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="transactions-%s.csv"`, time.Now().UTC().Format("2006-01-02")))
	h.Set("Cache-Control", "no-store")
	if _, err := e.w.Write(utf8BOM); err != nil {
		return err
	}
	e.out = csv.NewWriter(e.w)
	return e.out.Write(exportHeader)
}

// Writes one transaction. Called for every row, the first call starts the file.
func (e *csvExport) add(t entities.Transaction) error {
	if !e.isStarted() {
		if err := e.begin(); err != nil {
			return err
		}
	}
	if err := e.out.Write(
		[]string{
			t.Date,
			string(t.Type),
			csvSafe(t.Category.Name),
			formatAmount(t.Amount), // return as decimal amount in string
			csvSafe(t.Note),
		}); err != nil {
		return err
	}
	e.rows++
	if e.rows%exportFlushEvery == 0 {
		return e.flush()
	}
	return nil
}

// Ends the file. When there was no row, the file is just the header row.
func (e *csvExport) finish() error {
	if !e.isStarted() {
		if err := e.begin(); err != nil {
			return err
		}
	}
	return e.flush()
}

// Sends what is written so far to the client
func (e *csvExport) flush() error {
	e.out.Flush()
	if err := e.out.Error(); err != nil {
		return err
	}
	if err := e.rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}

// apply ' in front of lines that start with some special chars (to prevents CSV formula injection)
func csvSafe(s string) string {
	if s != "" && strings.IndexByte("=+-@\t\r", s[0]) >= 0 {
		return "'" + s
	}
	return s
}

// Cents as a decimal number with 2 digits, e.g. 1250 -> "12.50", 5 -> "0.05"
func formatAmount(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}
