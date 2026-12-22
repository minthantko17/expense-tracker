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

	// auth
	mux.HandleFunc("POST /auth/register", g.register)
	mux.HandleFunc("POST /auth/login", g.login)
	mux.HandleFunc("POST /auth/refresh", g.refresh)
	mux.HandleFunc("POST /auth/logout", g.logout)

	auth := middlewares.Auth(g.authService)
	protect := func(h http.HandlerFunc) http.Handler {
		return auth(h)
	}
	// can simplify without using protect by: mux.Handle("GET /transactions", auth(http.HandlerFunc(g.listTransactions)))

	// transactions
	mux.Handle("POST /transactions", protect(g.createTransaction))
	mux.Handle("GET /transactions", protect(g.listTransactions))
	mux.Handle("GET /transactions/export", protect(g.exportTransactions))
	mux.Handle("GET /transactions/summary", protect(g.transactionSummary))
	mux.Handle("GET /transactions/{id}", protect(g.getTransaction))
	mux.Handle("PUT /transactions/{id}", protect(g.updateTransaction))
	mux.Handle("DELETE /transactions/{id}", protect(g.deleteTransaction))

	// categories
	mux.Handle("GET /categories", protect(g.listCategories))
	mux.Handle("POST /categories", protect(g.createCategory))
	mux.Handle("PATCH /categories/{id}", protect(g.renameCategory))
	mux.Handle("DELETE /categories/{id}", protect(g.deleteCategory))
	mux.Handle("POST /categories/{id}/restore", protect(g.restoreCategory))

	return middlewares.Logger(mux)
}
