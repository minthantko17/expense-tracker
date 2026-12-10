//go:build integration

package integration

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
	"expense-tracker/internal/domain/repositories"
)

// Tests for test-spec/integration/category-repository.tsl.md: 44 frames.
// "Food & Dining" is a built-in expense category (migration 005).
const systemExpenseName = "Food & Dining"

// ids returns the ids of the categories, in the same order.
func categoryIDs(cs []entities.Category) []int64 {
	out := make([]int64, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

// TestCategoryRepo Create: 10 frames (TSL 2.1)

func TestCategoryRepo_Create_NewExpense(t *testing.T) { // U1 x T1 x D1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Create(context.Background(), me, entities.Expense, "Gym")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID <= 0 {
		t.Errorf("ID = %d, want greater than 0", got.ID)
	}
	if got.Type != entities.Expense || got.Name != "Gym" {
		t.Errorf("got type %q, name %q; want expense, Gym", got.Type, got.Name)
	}
	if got.UserID == nil || *got.UserID != me {
		t.Errorf("UserID = %v, want %d", got.UserID, me)
	}
	if got.ArchivedAt != nil {
		t.Errorf("ArchivedAt = %v, want empty", got.ArchivedAt)
	}
	if got.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero, want the time set by the database")
	}
	if _, err := repo.GetByID(context.Background(), me, got.ID); err != nil {
		t.Errorf("GetByID for the owner: %v", err)
	}
	if _, err := repo.GetByID(context.Background(), other, got.ID); !errors.Is(err, entities.ErrCategoryNotFound) {
		t.Errorf("GetByID for the other user: error = %v, want %v", err, entities.ErrCategoryNotFound)
	}
}

func TestCategoryRepo_Create_Income(t *testing.T) { // T2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Create(context.Background(), me, entities.Income, "Side job")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Type != entities.Income {
		t.Errorf("Type = %q, want %q", got.Type, entities.Income)
	}
}

func TestCategoryRepo_Create_UnknownType(t *testing.T) { // T3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Create(context.Background(), me, entities.Type("other"), "Gym")

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if n := countCustomCategories(t, 0); n != 0 {
		t.Errorf("the table has %d custom categories, want 0", n)
	}
}

func TestCategoryRepo_Create_UnknownUser(t *testing.T) { // U2
	resetTables(t)
	lastID := seedUser(t, "me@example.com")
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Create(context.Background(), lastID+1000, entities.Expense, "Gym") // nobody has this id

	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if n := countCustomCategories(t, 0); n != 0 {
		t.Errorf("the table has %d custom categories, want 0", n)
	}
}

func TestCategoryRepo_Create_NameTaken(t *testing.T) {
	cases := []struct {
		name       string
		archived   bool   // the existing category is archived
		createName string // the name that is asked for (the existing one is "Gym")
	}{
		{"D2_SameNameAndType", false, "Gym"},
		{"D3_OtherLetterCase", false, "gym"},
		{"D4_ArchivedCategoryKeepsItsName", true, "Gym"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			me := seedUser(t, "me@example.com")
			existing := seedCategory(t, me, entities.Expense, "Gym", c.archived)
			before := storedCategory(t, existing)
			repo := repositories.NewCategoryRepository(testDB)

			got, err := repo.Create(context.Background(), me, entities.Expense, c.createName)

			if !errors.Is(err, entities.ErrCategoryNameTaken) {
				t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNameTaken)
			}
			if got.ID != 0 {
				t.Errorf("got %+v, want an empty category", got)
			}
			if n := countCustomCategories(t, me); n != 1 {
				t.Errorf("the user has %d categories, want 1", n)
			}
			if after := storedCategory(t, existing); !sameCategory(after, before) {
				t.Errorf("the existing category changed: %+v, want %+v", after, before)
			}
		})
	}
}

func TestCategoryRepo_Create_NameAllowed(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(t *testing.T, me, other int64)
		typ        entities.Type
		createName string
	}{
		{"D5_OtherType", func(t *testing.T, me, other int64) {
			seedCategory(t, me, entities.Expense, "Gym", false)
		}, entities.Income, "Gym"},
		{"D6_AnotherUsersName", func(t *testing.T, me, other int64) {
			seedCategory(t, other, entities.Expense, "Gym", false)
		}, entities.Expense, "Gym"},
		{"D7_SystemName", func(t *testing.T, me, other int64) {}, entities.Expense, systemExpenseName},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			me := seedUser(t, "me@example.com")
			other := seedUser(t, "other@example.com")
			c.setup(t, me, other)
			repo := repositories.NewCategoryRepository(testDB)

			got, err := repo.Create(context.Background(), me, c.typ, c.createName)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Name != c.createName || got.Type != c.typ {
				t.Errorf("got type %q, name %q; want %q, %q", got.Type, got.Name, c.typ, c.createName)
			}
		})
	}
}

// TestCategoryRepo GetByID: 5 frames (TSL 2.2)

func TestCategoryRepo_GetByID(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(t *testing.T, me, other int64) int64 // returns the id to ask for
		wantErr error
		check   func(t *testing.T, got entities.Category)
	}{
		{"G1_OwnActive", func(t *testing.T, me, other int64) int64 {
			return seedCategory(t, me, entities.Expense, "Gym", false)
		}, nil, func(t *testing.T, got entities.Category) {
			if got.Name != "Gym" || got.Type != entities.Expense || got.ArchivedAt != nil {
				t.Errorf("got %+v, want an active expense category Gym", got)
			}
		}},
		{"G2_OwnArchived", func(t *testing.T, me, other int64) int64 {
			return seedCategory(t, me, entities.Expense, "Old", true)
		}, nil, func(t *testing.T, got entities.Category) {
			if got.Name != "Old" || got.ArchivedAt == nil {
				t.Errorf("got %+v, want the archived category Old", got)
			}
		}},
		{"G3_System", func(t *testing.T, me, other int64) int64 {
			return otherExpenseID
		}, nil, func(t *testing.T, got entities.Category) {
			if got.Name != "Other" || got.UserID != nil {
				t.Errorf("got %+v, want the system category Other (no owner)", got)
			}
		}},
		{"G4_UnknownID", func(t *testing.T, me, other int64) int64 {
			return seedCategory(t, me, entities.Expense, "Gym", false) + 1000
		}, entities.ErrCategoryNotFound, nil},
		{"G5_AnotherUsersCategory", func(t *testing.T, me, other int64) int64 {
			return seedCategory(t, other, entities.Expense, "Theirs", false)
		}, entities.ErrCategoryNotFound, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			me := seedUser(t, "me@example.com")
			other := seedUser(t, "other@example.com")
			id := c.setup(t, me, other)
			repo := repositories.NewCategoryRepository(testDB)

			got, err := repo.GetByID(context.Background(), me, id)

			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("error = %v, want %v", err, c.wantErr)
				}
				if got.ID != 0 {
					t.Errorf("got %+v, want an empty category", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.ID != id {
				t.Errorf("ID = %d, want %d", got.ID, id)
			}
			c.check(t, got)
		})
	}
}

// TestCategoryRepo List: 3 frames (TSL 2.3)

// seeds: my own Zumba, Gym (expense), Bonus (income) and an archived Old (expense), and another user's Theirs.
// Returns the id of the archived one.
func seedListCategories(t *testing.T, me, other int64) (archived int64) {
	t.Helper()
	seedCategory(t, me, entities.Expense, "Zumba", false)
	seedCategory(t, me, entities.Expense, "Gym", false)
	seedCategory(t, me, entities.Income, "Bonus", false)
	archived = seedCategory(t, me, entities.Expense, "Old", true)
	seedCategory(t, other, entities.Expense, "Theirs", false)
	return archived
}

// splits a list into the names of the system categories and of the user's own
func splitNames(cs []entities.Category) (system, own []string) {
	for _, c := range cs {
		if c.UserID == nil {
			system = append(system, c.Name)
		} else {
			own = append(own, c.Name)
		}
	}
	return system, own
}

func lowerCompare(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }

func TestCategoryRepo_List_SystemFirstThenOwn(t *testing.T) { // R1 x F1 x A1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedListCategories(t, me, other)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.List(context.Background(), me, "", false)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	system, own := splitNames(got)
	if len(system) != 26 {
		t.Errorf("got %d system categories, want 26", len(system))
	}
	if !slices.Equal(own, []string{"Bonus", "Gym", "Zumba"}) { // sorted by name; no archived, no other user's
		t.Errorf("own categories = %v, want [Bonus Gym Zumba]", own)
	}
	// the system ones come first: no system category after the first own one
	for i, c := range got {
		if i < len(system) && c.UserID != nil {
			t.Errorf("position %d is an own category, want all system categories first", i)
			break
		}
	}
	if !slices.IsSortedFunc(system, lowerCompare) {
		t.Errorf("system categories are not sorted by name: %v", system)
	}
}

func TestCategoryRepo_List_OnlyIncome(t *testing.T) { // R1 x F2 x A1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedListCategories(t, me, other)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.List(context.Background(), me, entities.Income, false)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, c := range got {
		if c.Type != entities.Income {
			t.Errorf("category %q has type %q, want only income", c.Name, c.Type)
		}
	}
	system, own := splitNames(got)
	if len(system) != 9 || !slices.Equal(own, []string{"Bonus"}) {
		t.Errorf("got %d system and own %v; want 9 system and [Bonus]", len(system), own)
	}
}

func TestCategoryRepo_List_IncludeArchived(t *testing.T) { // R1 x F1 x A2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	archived := seedListCategories(t, me, other)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.List(context.Background(), me, "", true)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !slices.Contains(categoryIDs(got), archived) {
		t.Error("the archived category is not in the result, want it included")
	}
	_, own := splitNames(got)
	if !slices.Equal(own, []string{"Bonus", "Gym", "Old", "Zumba"}) {
		t.Errorf("own categories = %v, want [Bonus Gym Old Zumba]", own)
	}
}

// TestCategoryRepo FindByName: 6 frames (TSL 2.4)

func TestCategoryRepo_FindByName(t *testing.T) {
	cases := []struct {
		name     string
		typ      entities.Type
		find     string
		wantName string // "" = must be not found
		check    func(t *testing.T, got entities.Category)
	}{
		{"N1_SystemName", entities.Expense, systemExpenseName, systemExpenseName, func(t *testing.T, got entities.Category) {
			if got.UserID != nil {
				t.Errorf("UserID = %v, want no owner (a system category)", got.UserID)
			}
		}},
		{"N2_OwnName", entities.Expense, "Gym", "Gym", nil},
		{"N3_OtherLetterCase", entities.Expense, "gym", "Gym", nil},
		{"N4_OtherType", entities.Income, "Gym", "", nil},
		{"N5_AnotherUsersName", entities.Expense, "Theirs", "", nil},
		{"N6_OwnArchived", entities.Expense, "Old", "Old", func(t *testing.T, got entities.Category) {
			if got.ArchivedAt == nil {
				t.Error("ArchivedAt is empty, want the archived category")
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			me := seedUser(t, "me@example.com")
			other := seedUser(t, "other@example.com")
			seedCategory(t, me, entities.Expense, "Gym", false)
			seedCategory(t, me, entities.Expense, "Old", true)
			seedCategory(t, other, entities.Expense, "Theirs", false)
			repo := repositories.NewCategoryRepository(testDB)

			got, err := repo.FindByName(context.Background(), me, c.typ, c.find)

			if c.wantName == "" {
				if !errors.Is(err, entities.ErrCategoryNotFound) {
					t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNotFound)
				}
				if got.ID != 0 {
					t.Errorf("got %+v, want an empty category", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Name != c.wantName || got.Type != c.typ {
				t.Errorf("got %q (%s), want %q (%s)", got.Name, got.Type, c.wantName, c.typ)
			}
			if c.check != nil {
				c.check(t, got)
			}
		})
	}
}

// TestCategoryRepo CountActive: 2 frames (TSL 2.5)

func TestCategoryRepo_CountActive_NoOwnCategories(t *testing.T) { // C1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.CountActive(context.Background(), me)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 0 {
		t.Errorf("got %d, want 0 (the system categories do not count)", got)
	}
}

func TestCategoryRepo_CountActive_OnlyOwnActive(t *testing.T) { // C2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedCategory(t, me, entities.Expense, "Gym", false)
	seedCategory(t, me, entities.Income, "Bonus", false)
	seedCategory(t, me, entities.Expense, "Old", true)
	for _, name := range []string{"A", "B", "C"} {
		seedCategory(t, other, entities.Expense, name, false)
	}
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.CountActive(context.Background(), me)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 2 {
		t.Errorf("got %d, want 2", got)
	}
}

// TestCategoryRepo Rename: 6 frames (TSL 2.6)

func TestCategoryRepo_Rename_OwnCategory(t *testing.T) { // W1 x M1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Gym", false)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Rename(context.Background(), me, id, "Fitness")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != id || got.Name != "Fitness" || got.Type != entities.Expense {
		t.Errorf("got %+v, want id %d, name Fitness, type expense", got, id)
	}
	if stored := storedCategory(t, id); stored.Name != "Fitness" {
		t.Errorf("stored name = %q, want %q", stored.Name, "Fitness")
	}
}

func TestCategoryRepo_Rename_NameTaken(t *testing.T) { // M2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Gym", false)
	seedCategory(t, me, entities.Expense, "Fitness", false)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Rename(context.Background(), me, id, "Fitness")

	if !errors.Is(err, entities.ErrCategoryNameTaken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNameTaken)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if stored := storedCategory(t, id); stored.Name != "Gym" {
		t.Errorf("stored name = %q, want it unchanged (Gym)", stored.Name)
	}
}

func TestCategoryRepo_Rename_OnlyLetterCase(t *testing.T) { // M3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "gym", false)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Rename(context.Background(), me, id, "Gym")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "Gym" {
		t.Errorf("Name = %q, want %q", got.Name, "Gym")
	}
	if stored := storedCategory(t, id); stored.Name != "Gym" {
		t.Errorf("stored name = %q, want %q", stored.Name, "Gym")
	}
}

func TestCategoryRepo_Rename_AnotherUsersCategory(t *testing.T) { // W2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	othersID := seedCategory(t, other, entities.Expense, "Theirs", false)
	before := storedCategory(t, othersID)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Rename(context.Background(), me, othersID, "Mine")

	if !errors.Is(err, entities.ErrCategoryNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNotFound)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if after := storedCategory(t, othersID); !sameCategory(after, before) {
		t.Errorf("the other user's category changed: %+v, want %+v", after, before)
	}
}

func TestCategoryRepo_Rename_SystemCategoryIsNotChanged(t *testing.T) { // W3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	before := storedCategory(t, otherExpenseID)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Rename(context.Background(), me, otherExpenseID, "Hacked")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Name != "Other" {
		t.Errorf("returned name = %q, want the unchanged %q", got.Name, "Other")
	}
	if after := storedCategory(t, otherExpenseID); !sameCategory(after, before) {
		t.Errorf("the system category changed: %+v, want %+v", after, before)
	}
}

func TestCategoryRepo_Rename_UnknownID(t *testing.T) { // W4
	resetTables(t)
	me := seedUser(t, "me@example.com")
	lastID := seedCategory(t, me, entities.Expense, "Gym", false)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Rename(context.Background(), me, lastID+1000, "Fitness") // nobody has this id

	if !errors.Is(err, entities.ErrCategoryNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNotFound)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
}

// TestCategoryRepo Delete: 4 frames (TSL 2.7)

func TestCategoryRepo_Delete_UnusedCategory(t *testing.T) { // D1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Gym", false)
	keptID := seedCategory(t, me, entities.Expense, "Zumba", false)
	repo := repositories.NewCategoryRepository(testDB)

	err := repo.Delete(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := repo.GetByID(context.Background(), me, id); !errors.Is(err, entities.ErrCategoryNotFound) {
		t.Errorf("GetByID after Delete: error = %v, want %v", err, entities.ErrCategoryNotFound)
	}
	storedCategory(t, keptID) // fails the test if the row is gone
}

func TestCategoryRepo_Delete_UsedCategory(t *testing.T) { // D2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Gym", false)
	in := sampleTransactionInput()
	in.CategoryID = id
	seedTransaction(t, me, in, hoursAgo(1))
	repo := repositories.NewCategoryRepository(testDB)

	err := repo.Delete(context.Background(), me, id)

	if !errors.Is(err, entities.ErrCategoryInUse) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryInUse)
	}
	storedCategory(t, id) // the category is still there
	if n := countTransactions(t, me); n != 1 {
		t.Errorf("the user has %d transactions, want 1", n)
	}
}

func TestCategoryRepo_Delete_NotOwn(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, other int64) int64 // returns the id to delete
	}{
		{"D3_AnotherUsersCategory", func(t *testing.T, other int64) int64 {
			return seedCategory(t, other, entities.Expense, "Theirs", false)
		}},
		{"D4_SystemCategory", func(t *testing.T, other int64) int64 { return otherExpenseID }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resetTables(t)
			me := seedUser(t, "me@example.com")
			other := seedUser(t, "other@example.com")
			id := c.setup(t, other)
			repo := repositories.NewCategoryRepository(testDB)

			err := repo.Delete(context.Background(), me, id)

			if !errors.Is(err, entities.ErrCategoryNotFound) {
				t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNotFound)
			}
			storedCategory(t, id) // fails the test if the row is gone
		})
	}
}

// TestCategoryRepo Archive: 3 frames (TSL 2.8)

func TestCategoryRepo_Archive_ActiveCategory(t *testing.T) { // H1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Gym", false)
	repo := repositories.NewCategoryRepository(testDB)

	err := repo.Archive(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stored := storedCategory(t, id); stored.ArchivedAt == nil {
		t.Error("ArchivedAt is empty, want it set")
	}
}

func TestCategoryRepo_Archive_KeepsOriginalTime(t *testing.T) { // H2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Old", true) // archived one hour ago
	before := storedCategory(t, id)
	repo := repositories.NewCategoryRepository(testDB)

	err := repo.Archive(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	after := storedCategory(t, id)
	if after.ArchivedAt == nil || !after.ArchivedAt.Equal(*before.ArchivedAt) {
		t.Errorf("ArchivedAt = %v, want the original %v", after.ArchivedAt, before.ArchivedAt)
	}
}

func TestCategoryRepo_Archive_AnotherUsersCategory(t *testing.T) { // H3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	othersID := seedCategory(t, other, entities.Expense, "Theirs", false)
	repo := repositories.NewCategoryRepository(testDB)

	err := repo.Archive(context.Background(), me, othersID)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stored := storedCategory(t, othersID); stored.ArchivedAt != nil {
		t.Errorf("the other user's category was archived: %v", stored.ArchivedAt)
	}
}

// TestCategoryRepo Restore: 3 frames (TSL 2.9)

func TestCategoryRepo_Restore_ArchivedCategory(t *testing.T) { // V1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Old", true)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Restore(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != id || got.ArchivedAt != nil {
		t.Errorf("got %+v, want id %d with an empty ArchivedAt", got, id)
	}
	if stored := storedCategory(t, id); stored.ArchivedAt != nil {
		t.Errorf("stored ArchivedAt = %v, want empty", stored.ArchivedAt)
	}
}

func TestCategoryRepo_Restore_AlreadyActive(t *testing.T) { // V2
	resetTables(t)
	me := seedUser(t, "me@example.com")
	id := seedCategory(t, me, entities.Expense, "Gym", false)
	before := storedCategory(t, id)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Restore(context.Background(), me, id)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !sameCategory(got, before) {
		t.Errorf("got %+v, want it unchanged: %+v", got, before)
	}
}

func TestCategoryRepo_Restore_AnotherUsersCategory(t *testing.T) { // V3
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	othersID := seedCategory(t, other, entities.Expense, "Theirs", true)
	before := storedCategory(t, othersID)
	repo := repositories.NewCategoryRepository(testDB)

	got, err := repo.Restore(context.Background(), me, othersID)

	if !errors.Is(err, entities.ErrCategoryNotFound) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNotFound)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if after := storedCategory(t, othersID); !sameCategory(after, before) {
		t.Errorf("the other user's category changed: %+v, want %+v", after, before)
	}
}

// TestCategoryRepo schema rules: 2 frames (TSL 2.10)

func TestCategoryRepo_DeletingUserDeletesTheirCategories(t *testing.T) { // S1
	resetTables(t)
	me := seedUser(t, "me@example.com")
	other := seedUser(t, "other@example.com")
	seedCategory(t, me, entities.Expense, "Gym", false)
	seedCategory(t, me, entities.Income, "Bonus", false)
	othersID := seedCategory(t, other, entities.Expense, "Theirs", false)
	systemBefore := countSystemCategories(t, "")

	if _, err := testDB.Exec(`DELETE FROM users WHERE id = ?`, me); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	if n := countCustomCategories(t, me); n != 0 {
		t.Errorf("the deleted user has %d categories, want 0", n)
	}
	storedCategory(t, othersID) // the other user's category is still there
	if n := countSystemCategories(t, ""); n != systemBefore {
		t.Errorf("%d system categories, want %d (unchanged)", n, systemBefore)
	}
}

func TestCategoryRepo_BuiltInCategories(t *testing.T) { // S2
	resetTables(t)

	if n := countSystemCategories(t, entities.Expense); n != 17 {
		t.Errorf("%d system expense categories, want 17", n)
	}
	if n := countSystemCategories(t, entities.Income); n != 9 {
		t.Errorf("%d system income categories, want 9", n)
	}
	for _, typ := range []entities.Type{entities.Expense, entities.Income} {
		var n int
		err := testDB.QueryRow(`SELECT COUNT(*) FROM categories WHERE user_id IS NULL AND type = ? AND name = 'Other'`, typ).Scan(&n)
		if err != nil {
			t.Fatalf("count Other: %v", err)
		}
		if n != 1 {
			t.Errorf("%d built-in %q categories named Other, want 1", n, typ)
		}
	}
}
