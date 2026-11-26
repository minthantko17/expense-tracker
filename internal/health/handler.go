package health

import (
	"context"
	"database/sql"
	"expense-tracker/internal/httpx"
	"net/http"
	"time"
)

type Handler struct {
	db *sql.DB
}

func NewHandler(db *sql.DB) *Handler {
	return &Handler{db: db}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.check)
}

func (h *Handler) check(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "Database can't be reached.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
