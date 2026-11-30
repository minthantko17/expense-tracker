package gateways

import (
	"expense-tracker/internal/src/middlewares"
	"net/http"
)

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()

	// system and docs
	mux.HandleFunc("GET /health", g.health)
	mux.HandleFunc("GET /docs", g.docsUI)
	mux.HandleFunc("GET /docs/openapi.yaml", g.docsSpec)

	// transactions
	mux.HandleFunc("POST /transactions", g.createTransaction)
	mux.HandleFunc("GET /transactions", g.listTransactions)
	mux.HandleFunc("GET /transactions/summary", g.transactionSummary)
	mux.HandleFunc("GET /transactions/{id}", g.getTransaction)
	mux.HandleFunc("PUT /transactions/{id}", g.updateTransaction)
	mux.HandleFunc("DELETE /transactions/{id}", g.deleteTransaction)

	return middlewares.Logger(mux)
}
