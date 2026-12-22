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

	var out *csv.Writer // nil until the file has been started
	rc := http.NewResponseController(w)

	// Send headers, BOM and header row first
	start := func() error {
		if out != nil {
			return nil
		}
		h := w.Header()
		h.Set("Content-Type", "text/csv; charset=utf-8")
		h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="transactions-%s.csv"`, time.Now().UTC().Format("2006-01-02")))
		h.Set("Cache-Control", "no-store") // private data
		if _, err := w.Write(utf8BOM); err != nil {
			return err
		}
		out = csv.NewWriter(w)
		return out.Write(exportHeader)
	}

	rows := 0
	err := g.transactionService.Export(r.Context(), userID, filter, func(t entities.Transaction) error {
		if err := start(); err != nil {
			return err
		}
		if err := out.Write(exportRow(t)); err != nil {
			return err
		}
		rows++
		if rows%exportFlushEvery == 0 {
			out.Flush()
			if err := out.Error(); err != nil {
				return err
			}
			if err := rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
				return err
			}
		}
		return nil
	})
	if err == nil {
		err = start() // no rows: the file is just the header row
	}
	if err == nil {
		out.Flush()
		err = out.Error()
	}

	if err != nil {
		if out == nil {
			writeError(w, err) // nothing was sent yet, so a normal error response is possible
			return
		}
		// Part of the file is already sent, so the status can not change. Abort the connection,
		// so the client sees a failed download and not a file that looks complete but is cut short.
		log.Printf("export stopped after %d rows: %v", rows, err)
		panic(http.ErrAbortHandler)
	}
}

// Export one CSV line of a transaction
func exportRow(t entities.Transaction) []string {
	return []string{
		t.Date,
		string(t.Type),
		csvSafe(t.Category.Name),
		formatAmount(t.Amount), // return as decimal amount in string
		csvSafe(t.Note),
	}
}

// apply ' in front of lines that start with some special chars (to prevents CSV formula injection)
func csvSafe(s string) string {
	if s != "" && strings.IndexByte("=+-@\t\r", s[0]) >= 0 {
		return "'" + s
	}
	return s
}

// Cents as a decimal number with 2 digits, e.g. 1250 -> "12.50", 5 -> "0.05".
func formatAmount(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}
