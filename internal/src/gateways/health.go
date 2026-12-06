package gateways

import (
	"context"
	"expense-tracker/internal/src/httpx"
	"net/http"
	"time"
)

func (g *Gateway) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := g.db.PingContext(ctx); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "Database can't be reached.")
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
