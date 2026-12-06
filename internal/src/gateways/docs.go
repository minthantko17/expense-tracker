package gateways

import (
	"net/http"

	"expense-tracker/docs"
)

func (g *Gateway) docsUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(docs.IndexHTML)
}

func (g *Gateway) docsSpec(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml")
	w.Write(docs.Spec)
}
