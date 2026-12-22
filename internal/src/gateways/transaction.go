package gateways

import (
	"net/http"
	"strconv"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/src/httpx"
)

func (g *Gateway) createTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	in, ok := httpx.DecodeJSON[entities.Input](w, r)
	if !ok {
		return
	}
	transaction, err := g.transactionService.Create(r.Context(), userID, in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, transaction)
}

func (g *Gateway) listTransactions(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	// filters
	q := r.URL.Query()
	filter := entities.ListFilter{
		Page:    1,                            // default page number
		Type:    entities.Type(q.Get("type")), // like type casting
		From:    q.Get("from"),
		To:      q.Get("to"),
		Keyword: q.Get("keyword"),
		Sort:    entities.SortField(q.Get("sort")),
		Order:   entities.SortOrder(q.Get("order")),
	}
	if !optionalInt(w, q.Get("page"), "page", &filter.Page) || !optionalInt(w, q.Get("size"), "size", &filter.Size) {
		return
	}
	if v := q.Get("category_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil || id <= 0 {
			httpx.Error(w, http.StatusBadRequest, "invalid category_id")
			return
		}
		filter.CategoryID = id
	}

	page, err := g.transactionService.List(r.Context(), userID, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, page)
}

func (g *Gateway) getTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	transaction, err := g.transactionService.GetByID(r.Context(), userID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, transaction)
}

func (g *Gateway) updateTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	in, ok := httpx.DecodeJSON[entities.Input](w, r)
	if !ok {
		return
	}

	transaction, err := g.transactionService.Update(r.Context(), userID, id, in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, transaction)
}

func (g *Gateway) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	err := g.transactionService.Delete(r.Context(), userID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *Gateway) transactionSummary(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	filter := entities.SummaryFilter{
		From: q.Get("from"),
		To:   q.Get("to"),
	}

	summary, err := g.transactionService.Summary(r.Context(), userID, filter)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, summary)
}

// helpers
func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

// Reads a whole-number query parameter. If it is not a number, the 400 is written here and false is returned, so the handler can stop.
// An empty value is fine (destination is left as it is).
func optionalInt(w http.ResponseWriter, value, name string, dst *int) bool {
	if value == "" {
		return true
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid "+name)
		return false
	}
	*dst = n
	return true
}
