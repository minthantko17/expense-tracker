package gateways

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/src/httpx"
)

func (g *Gateway) createTransaction(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput(w, r)
	if !ok {
		return
	}
	transaction, err := g.transactionService.Create(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, transaction)
}

func (g *Gateway) listTransactions(w http.ResponseWriter, r *http.Request) {
	filter := entities.ListFilter{
		Type: entities.Type(r.URL.Query().Get("type")), // like type casting
	}
	items, err := g.transactionService.List(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (g *Gateway) getTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	transaction, err := g.transactionService.GetByID(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, transaction)
}

func (g *Gateway) updateTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	in, ok := decodeInput(w, r)
	if !ok {
		return
	}

	transaction, err := g.transactionService.Update(r.Context(), id, in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, transaction)
}

func (g *Gateway) deleteTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	err := g.transactionService.Delete(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *Gateway) transactionSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := g.transactionService.Summary(r.Context())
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

func decodeInput(w http.ResponseWriter, r *http.Request) (entities.Input, bool) {
	var in entities.Input
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid json body")
		return entities.Input{}, false
	}
	return in, true
}

// convert to http errors
func writeError(w http.ResponseWriter, err error) {
	var validationError *entities.ValidationError
	switch {
	case errors.Is(err, entities.ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "transaction not found")
	case errors.As(err, &validationError):
		httpx.Error(w, http.StatusBadRequest, validationError.Message)
	default:
		log.Printf("internal server error: %v", err)
		httpx.Error(w, http.StatusInternalServerError, "internal server error")
	}
}
