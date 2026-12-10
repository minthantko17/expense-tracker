package gateways

import (
	"net/http"
	"strconv"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/src/httpx"
)

func (g *Gateway) listCategories(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	q := r.URL.Query()
	includeArchived := false
	if v := q.Get("include_archived"); v != "" {
		parsed, err := strconv.ParseBool(v)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "include_archived must be true or false")
			return
		}
		includeArchived = parsed
	}

	items, err := g.categoryService.List(
		r.Context(), userID,
		entities.Type(q.Get("type")), includeArchived,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (g *Gateway) createCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	in, ok := httpx.DecodeJSON[entities.CategoryInput](w, r)
	if !ok {
		return
	}

	category, err := g.categoryService.Create(r.Context(), userID, in.Type, in.Name)
	if err != nil {
		writeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusCreated, category)
}

func (g *Gateway) renameCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	body, ok := httpx.DecodeJSON[entities.CategoryUpdateInput](w, r)
	if !ok {
		return
	}

	category, err := g.categoryService.Rename(r.Context(), userID, id, body.Name)
	if err != nil {
		writeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, category)
}

func (g *Gateway) deleteCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	result, err := g.categoryService.Delete(r.Context(), userID, id)
	if err != nil {
		writeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]entities.DeleteResult{"result": result})
}

func (g *Gateway) restoreCategory(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUserID(w, r)
	if !ok {
		return
	}

	id, ok := parseID(w, r)
	if !ok {
		return
	}

	category, err := g.categoryService.Restore(r.Context(), userID, id)
	if err != nil {
		writeError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, category)
}
