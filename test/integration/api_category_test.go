//go:build integration

package integration

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"testing"

	"expense-tracker/internal/domain/entities"
)

// Tests for test-spec/integration/api.tsl.md, sections 2.14 to 2.19 (the /categories routes).
// The auth guard of these routes is tested in api_guard_test.go.

func categoryPath(id int64) string { return "/categories/" + strconv.FormatInt(id, 10) }

// GETs the categories with the given query ("" = none), checks the status is 200, and returns them.
func listCategories(t *testing.T, token, query string) []entities.Category {
	t.Helper()
	path := "/categories"
	if query != "" {
		path += "?" + query
	}
	rec := do(t, testHandler, http.MethodGet, path, token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d (body: %s)", path, rec.Code, http.StatusOK, rec.Body.String())
	}
	return decode[[]entities.Category](t, rec)
}

func categoryNames(cs []entities.Category) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

// seeds 20 active custom categories for the user (the limit)
func seedCategoriesUpToLimit(t *testing.T, userID int64) {
	t.Helper()
	for i := 1; i <= 20; i++ {
		seedCategory(t, userID, entities.Expense, "Filler "+strconv.Itoa(i), false)
	}
}

// TestAPI ListCategories: 5 frames (TSL 2.14)

// seeds the caller's Zumba, Gym (expense), Bonus (income) and an archived Old (expense), and another user's Theirs
func seedCategoryList(t *testing.T, callerID, otherID int64) {
	t.Helper()
	seedCategory(t, callerID, entities.Expense, "Zumba", false)
	seedCategory(t, callerID, entities.Expense, "Gym", false)
	seedCategory(t, callerID, entities.Income, "Bonus", false)
	seedCategory(t, callerID, entities.Expense, "Old", true)
	seedCategory(t, otherID, entities.Expense, "Theirs", false)
}

func TestAPI_ListCategories_Normal(t *testing.T) { // L1 x Y1 x A1
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	seedCategoryList(t, callerID, otherID)

	rec := do(t, testHandler, http.MethodGet, "/categories", token, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	names := categoryNames(decode[[]entities.Category](t, rec))
	if len(names) != 26+3 {
		t.Fatalf("got %d categories, want 29 (26 built-in and 3 of the caller): %v", len(names), names)
	}
	if got := names[26:]; !slices.Equal(got, []string{"Bonus", "Gym", "Zumba"}) { // after the built-in ones, sorted by name
		t.Errorf("the caller's categories = %v, want [Bonus Gym Zumba]", got)
	}
	if slices.Contains(names, "Old") || slices.Contains(names, "Theirs") {
		t.Errorf("the list has an archived or another user's category: %v", names)
	}

	// the fields of every item: no owner is shown
	for _, item := range decode[[]map[string]any](t, rec) {
		for _, key := range []string{"id", "type", "name", "archived_at", "created_at"} {
			if _, ok := item[key]; !ok {
				t.Errorf("item %v has no %q field", item["name"], key)
			}
		}
		if _, ok := item["user_id"]; ok {
			t.Errorf("item %v has a user_id field, want none", item["name"])
		}
	}
}

func TestAPI_ListCategories_OnlyIncome(t *testing.T) { // L1 x Y2
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	seedCategoryList(t, callerID, otherID)

	got := listCategories(t, token, "type=income")

	if len(got) != 9+1 { // the 9 built-in income categories and Bonus
		t.Errorf("got %d categories, want 10: %v", len(got), categoryNames(got))
	}
	for _, c := range got {
		if c.Type != entities.Income {
			t.Errorf("category %q has type %q, want only income", c.Name, c.Type)
		}
	}
}

func TestAPI_ListCategories_IncludeArchived(t *testing.T) { // L1 x A2
	resetTables(t)
	callerID, token, otherID := seedCallerAndOther(t)
	seedCategoryList(t, callerID, otherID)

	got := listCategories(t, token, "include_archived=true")

	var old *entities.Category
	for i := range got {
		if got[i].Name == "Old" {
			old = &got[i]
		}
	}
	if old == nil {
		t.Fatalf("the archived category is not in the list: %v", categoryNames(got))
	}
	if old.ArchivedAt == nil {
		t.Error("archived_at is null, want the time it was archived")
	}
}

func TestAPI_ListCategories_BadQuery(t *testing.T) {
	cases := []struct {
		name    string
		query   string
		message string
	}{
		{"Y3_UnknownType", "type=bonus", "type must be 'income' or 'expense'"},
		{"A3_BadIncludeArchived", "include_archived=maybe", "include_archived must be true or false"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			_, token, _ := seedCallerAndOther(t)

			rec := do(t, testHandler, http.MethodGet, "/categories?"+c.query, token, nil)

			assertError(t, rec, http.StatusBadRequest, c.message)
		})
	}
}

// TestAPI CreateCategory: 8 frames (TSL 2.15)

func TestAPI_CreateCategory_Valid(t *testing.T) { // B1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	otherToken := loginToken(t, "other@example.com")

	rec := do(t, testHandler, http.MethodPost, "/categories", token, entities.CategoryInput{Type: entities.Expense, Name: "Gym"})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	got := decode[entities.Category](t, rec)
	if got.ID <= 0 || got.Type != entities.Expense || got.Name != "Gym" || got.ArchivedAt != nil {
		t.Errorf("got %+v, want an id, expense, Gym and no archived_at", got)
	}
	if stored := storedCategory(t, got.ID); stored.UserID == nil || *stored.UserID != callerID {
		t.Errorf("stored owner = %v, want the caller (%d)", stored.UserID, callerID)
	}
	if slices.Contains(categoryNames(listCategories(t, otherToken, "")), "Gym") {
		t.Error("the other user sees the caller's category")
	}
}

func TestAPI_CreateCategory_Refused(t *testing.T) {
	cases := []struct {
		name      string
		setup     func(t *testing.T, callerID int64)
		body      any
		status    int
		message   string
		wantCount int // custom categories of the caller afterwards
	}{
		{"B2_NotJSON", nil, "{{", http.StatusBadRequest, "invalid json body", 0},
		{"B3_ExtraField", nil, `{"type":"expense","name":"Gym","user_id":5}`, http.StatusBadRequest, "invalid json body", 0},
		{"B4_NameOnlySpaces", nil, entities.CategoryInput{Type: entities.Expense, Name: "   "}, http.StatusBadRequest, "name is required", 0},
		{"E1_BuiltInName", nil, entities.CategoryInput{Type: entities.Expense, Name: "food & dining"},
			http.StatusConflict, "category name already in use", 0},
		{"E2_OwnActiveName", func(t *testing.T, callerID int64) {
			seedCategory(t, callerID, entities.Expense, "Gym", false)
		}, entities.CategoryInput{Type: entities.Expense, Name: "gym"}, http.StatusConflict, "category name already in use", 1},
		{"M1_LimitReached", func(t *testing.T, callerID int64) {
			seedCategoriesUpToLimit(t, callerID)
		}, entities.CategoryInput{Type: entities.Expense, Name: "One too many"}, http.StatusUnprocessableEntity, "category limit reached", 20},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			callerID, token, _ := seedCallerAndOther(t)
			if c.setup != nil {
				c.setup(t, callerID)
			}

			rec := do(t, testHandler, http.MethodPost, "/categories", token, c.body)

			assertError(t, rec, c.status, c.message)
			if n := countCustomCategories(t, 0); n != c.wantCount {
				t.Errorf("the table has %d custom categories, want %d (nothing saved)", n, c.wantCount)
			}
		})
	}
}

func TestAPI_CreateCategory_RestoresArchivedOne(t *testing.T) { // E3
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	archivedID := seedCategory(t, callerID, entities.Expense, "Gym", true)

	rec := do(t, testHandler, http.MethodPost, "/categories", token, entities.CategoryInput{Type: entities.Expense, Name: "Gym"})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	got := decode[entities.Category](t, rec)
	if got.ID != archivedID || got.ArchivedAt != nil {
		t.Errorf("got id %d, archived_at %v; want the same id %d and no archived_at", got.ID, got.ArchivedAt, archivedID)
	}
	if stored := storedCategory(t, archivedID); stored.ArchivedAt != nil {
		t.Errorf("stored archived_at = %v, want empty", stored.ArchivedAt)
	}
	if n := countCustomCategories(t, callerID); n != 1 {
		t.Errorf("the caller has %d categories, want 1 (nothing new was created)", n)
	}
}

// TestAPI RenameCategory: 6 frames (TSL 2.16)

func TestAPI_RenameCategory_Valid(t *testing.T) { // J1 x K1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedCategory(t, callerID, entities.Expense, "Gym", false)

	rec := do(t, testHandler, http.MethodPatch, categoryPath(id), token, entities.CategoryUpdateInput{Name: "Fitness"})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	got := decode[entities.Category](t, rec)
	if got.ID != id || got.Name != "Fitness" || got.Type != entities.Expense {
		t.Errorf("got %+v, want id %d, name Fitness, type expense", got, id)
	}
	if stored := storedCategory(t, id); stored.Name != "Fitness" {
		t.Errorf("stored name = %q, want %q", stored.Name, "Fitness")
	}
}

func TestAPI_RenameCategory_Refused(t *testing.T) {
	cases := []struct {
		name    string
		target  func(t *testing.T, callerID, otherID int64) (path string, id int64) // id 0 = nothing to compare
		body    any
		status  int
		message string
	}{
		{"K2_TypeFieldIsRefused", func(t *testing.T, callerID, otherID int64) (string, int64) {
			id := seedCategory(t, callerID, entities.Expense, "Gym", false)
			return categoryPath(id), id
		}, `{"name":"Fitness","type":"income"}`, http.StatusBadRequest, "invalid json body"},
		{"J2_AnotherUsersCategory", func(t *testing.T, callerID, otherID int64) (string, int64) {
			id := seedCategory(t, otherID, entities.Expense, "Theirs", false)
			return categoryPath(id), id
		}, entities.CategoryUpdateInput{Name: "Mine"}, http.StatusNotFound, "category not found"},
		{"J3_NotANumber", func(t *testing.T, callerID, otherID int64) (string, int64) {
			return "/categories/abc", 0
		}, entities.CategoryUpdateInput{Name: "Mine"}, http.StatusBadRequest, "invalid id"},
		{"J4_BuiltInCategory", func(t *testing.T, callerID, otherID int64) (string, int64) {
			return categoryPath(otherExpenseID), otherExpenseID
		}, entities.CategoryUpdateInput{Name: "Hacked"}, http.StatusForbidden, "system category cannot be modified"},
		{"J5_ArchivedCategory", func(t *testing.T, callerID, otherID int64) (string, int64) {
			id := seedCategory(t, callerID, entities.Expense, "Old", true)
			return categoryPath(id), id
		}, entities.CategoryUpdateInput{Name: "Fitness"}, http.StatusConflict, "category is archived"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			callerID, token, otherID := seedCallerAndOther(t)
			path, id := c.target(t, callerID, otherID)
			var before entities.Category
			if id != 0 {
				before = storedCategory(t, id)
			}

			rec := do(t, testHandler, http.MethodPatch, path, token, c.body)

			assertError(t, rec, c.status, c.message)
			if id != 0 {
				if after := storedCategory(t, id); !sameCategory(after, before) {
					t.Errorf("the category changed: %+v, want %+v", after, before)
				}
			}
		})
	}
}

// TestAPI DeleteCategory: 4 frames (TSL 2.17)

// reads {"result": "..."} from a delete response
func deleteResult(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	return decode[map[string]string](t, rec)["result"]
}

func TestAPI_DeleteCategory_Unused(t *testing.T) { // D1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedCategory(t, callerID, entities.Expense, "Gym", false)

	rec := do(t, testHandler, http.MethodDelete, categoryPath(id), token, nil)

	if got := deleteResult(t, rec); got != "deleted" {
		t.Errorf("result = %q, want %q", got, "deleted")
	}
	if slices.Contains(categoryNames(listCategories(t, token, "include_archived=true")), "Gym") {
		t.Error("the category is still listed, want it gone for good")
	}
}

func TestAPI_DeleteCategory_Used(t *testing.T) { // D2
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedCategory(t, callerID, entities.Expense, "Gym", false)
	in := sampleTransactionInput()
	in.CategoryID = id
	txID := seedTransaction(t, callerID, in, hoursAgo(1))

	rec := do(t, testHandler, http.MethodDelete, categoryPath(id), token, nil)

	if got := deleteResult(t, rec); got != "archived" {
		t.Errorf("result = %q, want %q", got, "archived")
	}
	if slices.Contains(categoryNames(listCategories(t, token, "")), "Gym") {
		t.Error("the archived category is in the default list")
	}
	if !slices.Contains(categoryNames(listCategories(t, token, "include_archived=true")), "Gym") {
		t.Error("the archived category is missing with include_archived=true")
	}
	rec = do(t, testHandler, http.MethodGet, idPath(txID), token, nil)
	if got := decode[entities.Transaction](t, rec); got.Category.Name != "Gym" || !got.Category.IsArchived {
		t.Errorf("the transaction shows category %+v, want Gym, archived", got.Category)
	}
}

func TestAPI_DeleteCategory_Refused(t *testing.T) {
	cases := []struct {
		name    string
		target  func(t *testing.T, otherID int64) int64
		status  int
		message string
	}{
		{"D3_BuiltInCategory", func(t *testing.T, otherID int64) int64 { return otherExpenseID },
			http.StatusForbidden, "system category cannot be modified"},
		{"D4_AnotherUsersCategory", func(t *testing.T, otherID int64) int64 {
			return seedCategory(t, otherID, entities.Expense, "Theirs", false)
		}, http.StatusNotFound, "category not found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			_, token, otherID := seedCallerAndOther(t)
			id := c.target(t, otherID)
			before := storedCategory(t, id)

			rec := do(t, testHandler, http.MethodDelete, categoryPath(id), token, nil)

			assertError(t, rec, c.status, c.message)
			if after := storedCategory(t, id); !sameCategory(after, before) {
				t.Errorf("the category changed: %+v, want %+v", after, before)
			}
		})
	}
}

// TestAPI RestoreCategory: 4 frames (TSL 2.18)

func TestAPI_RestoreCategory_Valid(t *testing.T) { // V1
	resetTables(t)
	callerID, token, _ := seedCallerAndOther(t)
	id := seedCategory(t, callerID, entities.Expense, "Old", true)

	rec := do(t, testHandler, http.MethodPost, categoryPath(id)+"/restore", token, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := decode[entities.Category](t, rec); got.ID != id || got.ArchivedAt != nil {
		t.Errorf("got id %d, archived_at %v; want id %d and no archived_at", got.ID, got.ArchivedAt, id)
	}
	if !slices.Contains(categoryNames(listCategories(t, token, "")), "Old") {
		t.Error("the restored category is not in the default list")
	}
}

func TestAPI_RestoreCategory_Refused(t *testing.T) {
	cases := []struct {
		name    string
		target  func(t *testing.T, callerID, otherID int64) int64
		status  int
		message string
	}{
		{"V2_BuiltInCategory", func(t *testing.T, callerID, otherID int64) int64 { return otherExpenseID },
			http.StatusForbidden, "system category cannot be modified"},
		{"V3_AnotherUsersCategory", func(t *testing.T, callerID, otherID int64) int64 {
			return seedCategory(t, otherID, entities.Expense, "Theirs", true)
		}, http.StatusNotFound, "category not found"},
		{"V4_LimitReached", func(t *testing.T, callerID, otherID int64) int64 {
			seedCategoriesUpToLimit(t, callerID)
			return seedCategory(t, callerID, entities.Expense, "Old", true)
		}, http.StatusUnprocessableEntity, "category limit reached"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			callerID, token, otherID := seedCallerAndOther(t)
			id := c.target(t, callerID, otherID)
			before := storedCategory(t, id)

			rec := do(t, testHandler, http.MethodPost, categoryPath(id)+"/restore", token, nil)

			assertError(t, rec, c.status, c.message)
			if after := storedCategory(t, id); !sameCategory(after, before) {
				t.Errorf("the category changed: %+v, want %+v", after, before)
			}
		})
	}
}

// TestAPI CategoryLifecycle: 1 frame (TSL 2.19)

func TestAPI_CategoryLifecycle(t *testing.T) { // W2
	resetTables(t)
	_, token, _ := seedCallerAndOther(t)
	mustStatus := func(step string, rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if got := rec.Code; got != want {
			t.Fatalf("%s: status = %d, want %d (body: %s)", step, got, want, rec.Body.String())
		}
	}
	newTransaction := func(categoryID int64) *httptest.ResponseRecorder {
		in := sampleTransactionInput()
		in.CategoryID = categoryID
		return do(t, testHandler, http.MethodPost, "/transactions", token, in)
	}

	// create "Gym" and use it
	rec := do(t, testHandler, http.MethodPost, "/categories", token, entities.CategoryInput{Type: entities.Expense, Name: "Gym"})
	mustStatus("create the category", rec, http.StatusCreated)
	gymID := decode[entities.Category](t, rec).ID
	rec = newTransaction(gymID)
	mustStatus("create a transaction in it", rec, http.StatusCreated)
	txID := decode[entities.Transaction](t, rec).ID

	// delete it: it is archived, not removed
	rec = do(t, testHandler, http.MethodDelete, categoryPath(gymID), token, nil)
	mustStatus("delete the category", rec, http.StatusOK)
	if got := decode[map[string]string](t, rec)["result"]; got != "archived" {
		t.Fatalf("delete result = %q, want %q", got, "archived")
	}
	if slices.Contains(categoryNames(listCategories(t, token, "")), "Gym") {
		t.Error("the archived category is in the default list")
	}
	var archived *entities.Category
	list := listCategories(t, token, "include_archived=true")
	for i := range list {
		if list[i].Name == "Gym" {
			archived = &list[i]
		}
	}
	if archived == nil || archived.ArchivedAt == nil {
		t.Fatalf("with include_archived the list has %+v for Gym, want it archived", archived)
	}

	// the old transaction keeps it, a new one cannot use it
	rec = do(t, testHandler, http.MethodGet, idPath(txID), token, nil)
	mustStatus("get the old transaction", rec, http.StatusOK)
	if got := decode[entities.Transaction](t, rec); !got.Category.IsArchived {
		t.Errorf("the old transaction shows category %+v, want it archived", got.Category)
	}
	assertError(t, newTransaction(gymID), http.StatusConflict, "category is archived")

	// create "Gym" again: the same category comes back, and can be used
	rec = do(t, testHandler, http.MethodPost, "/categories", token, entities.CategoryInput{Type: entities.Expense, Name: "Gym"})
	mustStatus("create the category again", rec, http.StatusCreated)
	if got := decode[entities.Category](t, rec); got.ID != gymID || got.ArchivedAt != nil {
		t.Errorf("got id %d, archived_at %v; want the same id %d and no archived_at", got.ID, got.ArchivedAt, gymID)
	}
	mustStatus("create a transaction in the restored category", newTransaction(gymID), http.StatusCreated)
}
