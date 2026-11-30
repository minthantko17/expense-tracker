package transaction

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/httpx"
	"expense-tracker/internal/src/services"
)

type Handler struct {
	svc *services.TransactionService
}

func NewHandler(svc *services.TransactionService) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /transactions", h.create)
	mux.HandleFunc("GET /transactions", h.list)
	mux.HandleFunc("GET /transactions/{id}", h.get)
	mux.HandleFunc("PUT /transactions/{id}", h.update)
	mux.HandleFunc("DELETE /transactions/{id}", h.delete)
	mux.HandleFunc("GET /transactions/summary", h.summary)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeInput(w, r)
	if !ok {
		return
	}
	transaction, err := h.svc.Create(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, transaction)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	filter := entities.ListFilter{
		Type: entities.Type(r.URL.Query().Get("type")), // like type casting
	}
	items, err := h.svc.List(r.Context(), filter)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	transaction, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, transaction)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	in, ok := decodeInput(w, r)
	if !ok {
		return
	}

	transaction, err := h.svc.Update(r.Context(), id, in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, transaction)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}

	err := h.svc.Delete(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.svc.Summary(r.Context())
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
