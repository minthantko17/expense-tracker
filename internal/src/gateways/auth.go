package gateways

import (
	"net/http"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/src/httpx"
)

// refreshRequest is the body of /auth/refresh and /auth/logout.
type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (g *Gateway) register(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[entities.Credentials](w, r)
	if !ok {
		return
	}
	user, err := g.authService.Register(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, user)
}

func (g *Gateway) login(w http.ResponseWriter, r *http.Request) {
	in, ok := httpx.DecodeJSON[entities.Credentials](w, r)
	if !ok {
		return
	}
	tokens, err := g.authService.Login(r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, tokens)
}

func (g *Gateway) refresh(w http.ResponseWriter, r *http.Request) {
	req, ok := httpx.DecodeJSON[refreshRequest](w, r)
	if !ok {
		return
	}
	tokens, err := g.authService.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, tokens)
}

func (g *Gateway) logout(w http.ResponseWriter, r *http.Request) {
	req, ok := httpx.DecodeJSON[refreshRequest](w, r)
	if !ok {
		return
	}
	if err := g.authService.Logout(r.Context(), req.RefreshToken); err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
