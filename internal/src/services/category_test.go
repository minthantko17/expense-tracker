package services

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"expense-tracker/internal/domain/entities"
)

// Tests for test-spec/unit/category.tsl.md: 41 frames.
// The caller is always user 7.

var errBoom = errors.New("mock-db-error")

// An active category owned by user 7
func ownCategory(id int64, typ entities.Type, name string) entities.Category {
	owner := int64(7)
	return entities.Category{ID: id, UserID: &owner, Type: typ, Name: name}
}

// An archived category owned by user 7
func ownArchivedCategory(id int64, typ entities.Type, name string) entities.Category {
	c := ownCategory(id, typ, name)
	at := testNow
	c.ArchivedAt = &at
	return c
}

// A system category (no owner)
func systemCategory(id int64, typ entities.Type, name string) entities.Category {
	return entities.Category{ID: id, Type: typ, Name: name}
}

// TestValidateCategoryName: 6 frames (TSL 2.1)
func TestValidateCategoryName(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string // expected cleaned name (checked only when wantErr is "")
		wantErr string // expected error message ("" = no error expected)
	}{
		{name: "N1 typical", in: "Gym", want: "Gym"},
		{name: "N2 30 multi-byte characters", in: strings.Repeat("あ", 30), want: strings.Repeat("あ", 30)},
		{name: "N3 spaces around are trimmed", in: "  Gym  ", want: "Gym"},
		{name: "N4 31 characters", in: strings.Repeat("a", 31), wantErr: "name must be at most 30 characters"},
		{name: "N5 only spaces", in: "   ", wantErr: "name is required"},
		{name: "N6 control character", in: "a\nb", wantErr: "name must not contain control characters"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := validateCategoryName(tc.in)

			if tc.wantErr != "" {
				var ve *entities.ValidationError
				if !errors.As(err, &ve) {
					t.Fatalf("expected a ValidationError, received %v", err)
				}
				if ve.Message != tc.wantErr {
					t.Errorf("error message = %q, want %q", ve.Message, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

// TestEditable: 3 frames (TSL 2.2)
func TestEditable(t *testing.T) {
	own := ownCategory(3, entities.Expense, "Gym")
	tests := []struct {
		name    string
		cat     entities.Category
		getErr  error
		wantErr error
	}{
		{name: "E1 own category", cat: own},
		{name: "E2 not found", getErr: entities.ErrCategoryNotFound, wantErr: entities.ErrCategoryNotFound},
		{name: "E3 system category", cat: systemCategory(3, entities.Expense, "Food"), wantErr: entities.ErrSystemCategory},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCategoryRepo()
			repo.cat, repo.getErr = tc.cat, tc.getErr
			svc := NewCategoryService(repo)

			got, err := svc.editable(context.Background(), 7, 3)

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				if got.ID != 0 {
					t.Errorf("got %+v, want an empty category", got)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got != own {
					t.Errorf("got %+v, want %+v", got, own)
				}
			}
			if repo.gotUserID != 7 || repo.gotID != 3 {
				t.Errorf("repository got userID %d, id %d; want 7, 3", repo.gotUserID, repo.gotID)
			}
		})
	}
}

// TestList: 4 frames (TSL 2.3)
func TestCategoryList_ReturnsItemsAndPassesFilter(t *testing.T) {
	food := systemCategory(1, entities.Expense, "Food")
	gym := ownCategory(2, entities.Expense, "Gym")
	salary := systemCategory(3, entities.Income, "Salary")

	tests := []struct {
		name            string
		typ             entities.Type
		includeArchived bool
		items           []entities.Category
	}{
		{name: "F1 x R1 no filter", typ: "", includeArchived: false, items: []entities.Category{food, gym}},
		{name: "F2 income and archived (both reach the repository)", typ: entities.Income, includeArchived: true, items: []entities.Category{salary}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCategoryRepo()
			repo.list = tc.items
			svc := NewCategoryService(repo)

			got, err := svc.List(context.Background(), 7, tc.typ, tc.includeArchived)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(got, tc.items) {
				t.Errorf("got %+v, want %+v", got, tc.items)
			}
			if repo.gotUserID != 7 || repo.gotType != tc.typ || repo.gotIncludeArchived != tc.includeArchived {
				t.Errorf("repository got userID %d, type %q, includeArchived %v; want 7, %q, %v",
					repo.gotUserID, repo.gotType, repo.gotIncludeArchived, tc.typ, tc.includeArchived)
			}
		})
	}
}

func TestCategoryList_UnknownTypeDoesNotCallRepo(t *testing.T) { // F3
	repo := newCategoryRepo()
	svc := NewCategoryService(repo)

	_, err := svc.List(context.Background(), 7, "transfer", false)

	var ve *entities.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, received %v", err)
	}
	if ve.Message != "type must be 'income' or 'expense'" {
		t.Errorf("error message = %q", ve.Message)
	}
	if len(repo.calls) != 0 {
		t.Errorf("repository was called: %v", repo.calls)
	}
}

func TestCategoryList_RepoErrorIsReturned(t *testing.T) { // R2
	repo := newCategoryRepo()
	repo.listErr = errBoom
	svc := NewCategoryService(repo)

	got, err := svc.List(context.Background(), 7, "", false)

	if !errors.Is(err, errBoom) {
		t.Fatalf("error = %v, want %v", err, errBoom)
	}
	if got != nil {
		t.Errorf("got %+v, want nil", got)
	}
}

// TestCreate: 12 frames (TSL 2.4)
func TestCategoryCreate_NewCategory(t *testing.T) { // Y1 x M1 x E1 x L1 x R1
	repo := newCategoryRepo()
	repo.created = ownCategory(10, entities.Expense, "Gym")
	svc := NewCategoryService(repo)

	got, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != repo.created {
		t.Errorf("got %+v, want %+v", got, repo.created)
	}
	if repo.gotUserID != 7 || repo.gotType != entities.Expense || repo.gotName != "Gym" {
		t.Errorf("Create got userID %d, type %q, name %q; want 7, expense, Gym", repo.gotUserID, repo.gotType, repo.gotName)
	}
}

func TestCategoryCreate_TrimsName(t *testing.T) { // M2
	repo := newCategoryRepo()
	svc := NewCategoryService(repo)

	_, err := svc.Create(context.Background(), 7, entities.Expense, "  Gym  ")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.gotFindName != "Gym" || repo.gotName != "Gym" {
		t.Errorf("lookup got %q and Create got %q, want %q for both", repo.gotFindName, repo.gotName, "Gym")
	}
}

func TestCategoryCreate_InvalidInputDoesNotCallRepo(t *testing.T) {
	tests := []struct {
		name string
		typ  entities.Type
		in   string
	}{
		{name: "Y2 unknown type", typ: "transfer", in: "Gym"},
		{name: "M3 name with only spaces", typ: entities.Expense, in: "   "},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCategoryRepo()
			svc := NewCategoryService(repo)

			got, err := svc.Create(context.Background(), 7, tc.typ, tc.in)

			var ve *entities.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("expected a ValidationError, received %v", err)
			}
			if got.ID != 0 {
				t.Errorf("got %+v, want an empty category", got)
			}
			if len(repo.calls) != 0 {
				t.Errorf("repository was called: %v", repo.calls)
			}
		})
	}
}

func TestCategoryCreate_NameAlreadyUsed(t *testing.T) {
	tests := []struct {
		name  string
		found entities.Category
	}{
		{name: "E2 an active category of the user", found: ownCategory(5, entities.Expense, "Gym")},
		{name: "E3 a system category", found: systemCategory(5, entities.Expense, "Gym")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCategoryRepo()
			repo.found, repo.findErr = tc.found, nil
			svc := NewCategoryService(repo)

			got, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

			if !errors.Is(err, entities.ErrCategoryNameTaken) {
				t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNameTaken)
			}
			if got.ID != 0 {
				t.Errorf("got %+v, want an empty category", got)
			}
			if repo.callCount("Create") != 0 || repo.callCount("Restore") != 0 {
				t.Errorf("nothing should be created or restored, calls: %v", repo.calls)
			}
		})
	}
}

func TestCategoryCreate_RestoresOwnArchivedCategory(t *testing.T) { // E4
	repo := newCategoryRepo()
	repo.found, repo.findErr = ownArchivedCategory(5, entities.Expense, "Gym"), nil
	repo.restored = ownCategory(5, entities.Expense, "Gym")
	svc := NewCategoryService(repo)

	got, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != repo.restored {
		t.Errorf("got %+v, want %+v", got, repo.restored)
	}
	if repo.callCount("Restore") != 1 || repo.gotID != 5 {
		t.Errorf("Restore calls = %d with id %d, want 1 with id 5", repo.callCount("Restore"), repo.gotID)
	}
	if repo.callCount("Create") != 0 {
		t.Error("a new category was created, want a restore only")
	}
}

func TestCategoryCreate_LookupErrorIsReturned(t *testing.T) { // E5
	repo := newCategoryRepo()
	repo.findErr = errBoom
	svc := NewCategoryService(repo)

	got, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

	if !errors.Is(err, errBoom) {
		t.Fatalf("error = %v, want %v", err, errBoom)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if repo.callCount("Create") != 0 {
		t.Error("a category was created after the lookup failed")
	}
}

func TestCategoryCreate_LimitBoundary(t *testing.T) {
	t.Run("L2 19 categories is allowed", func(t *testing.T) {
		repo := newCategoryRepo()
		repo.count = 19
		svc := NewCategoryService(repo)

		_, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if repo.callCount("Create") != 1 {
			t.Errorf("Create calls = %d, want 1", repo.callCount("Create"))
		}
	})

	t.Run("L3 20 categories is refused", func(t *testing.T) {
		repo := newCategoryRepo()
		repo.count = 20
		svc := NewCategoryService(repo)

		got, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

		if !errors.Is(err, entities.ErrCategoryLimit) {
			t.Fatalf("error = %v, want %v", err, entities.ErrCategoryLimit)
		}
		if got.ID != 0 {
			t.Errorf("got %+v, want an empty category", got)
		}
		if repo.callCount("Create") != 0 {
			t.Error("a category was created at the limit")
		}
	})

	t.Run("L4 20 categories also stops a restore", func(t *testing.T) {
		repo := newCategoryRepo()
		repo.found, repo.findErr = ownArchivedCategory(5, entities.Expense, "Gym"), nil
		repo.count = 20
		svc := NewCategoryService(repo)

		_, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

		if !errors.Is(err, entities.ErrCategoryLimit) {
			t.Fatalf("error = %v, want %v", err, entities.ErrCategoryLimit)
		}
		if repo.callCount("Restore") != 0 {
			t.Error("a category was restored at the limit")
		}
	})
}

func TestCategoryCreate_RepoErrorIsReturned(t *testing.T) { // R2
	repo := newCategoryRepo()
	repo.createErr = errBoom
	svc := NewCategoryService(repo)

	got, err := svc.Create(context.Background(), 7, entities.Expense, "Gym")

	if !errors.Is(err, errBoom) {
		t.Fatalf("error = %v, want %v", err, errBoom)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
}

// TestRename: 7 frames (TSL 2.5)
func TestCategoryRename_Succeeds(t *testing.T) { // M1 x C1 x F1 x R1
	repo := newCategoryRepo()
	repo.cat = ownCategory(3, entities.Expense, "Gym")
	repo.renamed = ownCategory(3, entities.Expense, "Fitness")
	svc := NewCategoryService(repo)

	got, err := svc.Rename(context.Background(), 7, 3, "  Fitness  ")

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != repo.renamed {
		t.Errorf("got %+v, want %+v", got, repo.renamed)
	}
	if repo.gotFindType != entities.Expense || repo.gotFindName != "Fitness" {
		t.Errorf("lookup got type %q, name %q; want expense, Fitness", repo.gotFindType, repo.gotFindName)
	}
	if repo.gotUserID != 7 || repo.gotID != 3 || repo.gotName != "Fitness" {
		t.Errorf("Rename got userID %d, id %d, name %q; want 7, 3, Fitness", repo.gotUserID, repo.gotID, repo.gotName)
	}
}

func TestCategoryRename_InvalidNameDoesNotCallRepo(t *testing.T) { // M2
	repo := newCategoryRepo()
	svc := NewCategoryService(repo)

	_, err := svc.Rename(context.Background(), 7, 3, "   ")

	var ve *entities.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected a ValidationError, received %v", err)
	}
	if len(repo.calls) != 0 {
		t.Errorf("repository was called: %v", repo.calls)
	}
}

func TestCategoryRename_NotAllowed(t *testing.T) {
	tests := []struct {
		name    string
		cat     entities.Category
		wantErr error
	}{
		{name: "C2 system category", cat: systemCategory(3, entities.Expense, "Food"), wantErr: entities.ErrSystemCategory},
		{name: "C3 archived category", cat: ownArchivedCategory(3, entities.Expense, "Gym"), wantErr: entities.ErrCategoryArchived},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCategoryRepo()
			repo.cat = tc.cat
			svc := NewCategoryService(repo)

			got, err := svc.Rename(context.Background(), 7, 3, "Fitness")

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if got.ID != 0 {
				t.Errorf("got %+v, want an empty category", got)
			}
			if repo.callCount("Rename") != 0 {
				t.Error("the category was renamed")
			}
		})
	}
}

func TestCategoryRename_NameLookup(t *testing.T) {
	tests := []struct {
		name    string
		found   entities.Category
		wantErr error
	}{
		{name: "F2 a different category has the name", found: systemCategory(99, entities.Expense, "Fitness"), wantErr: entities.ErrCategoryNameTaken},
		{name: "F3 the category itself (only the letter case changes)", found: ownCategory(3, entities.Expense, "gym")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := newCategoryRepo()
			repo.cat = ownCategory(3, entities.Expense, "gym")
			repo.found, repo.findErr = tc.found, nil
			svc := NewCategoryService(repo)

			_, err := svc.Rename(context.Background(), 7, 3, "Fitness")

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				if repo.callCount("Rename") != 0 {
					t.Error("the category was renamed")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if repo.callCount("Rename") != 1 {
				t.Errorf("Rename calls = %d, want 1", repo.callCount("Rename"))
			}
		})
	}
}

func TestCategoryRename_RepoErrorIsReturned(t *testing.T) { // R2
	repo := newCategoryRepo()
	repo.cat = ownCategory(3, entities.Expense, "Gym")
	repo.renameErr = entities.ErrCategoryNameTaken // e.g. two requests at the same moment, caught by the database
	svc := NewCategoryService(repo)

	got, err := svc.Rename(context.Background(), 7, 3, "Fitness")

	if !errors.Is(err, entities.ErrCategoryNameTaken) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryNameTaken)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
}

// TestDelete: 5 frames (TSL 2.6)
func TestCategoryDelete_RemovesUnusedCategory(t *testing.T) { // C1 x D1
	repo := newCategoryRepo()
	repo.cat = ownCategory(3, entities.Expense, "Gym")
	svc := NewCategoryService(repo)

	got, err := svc.Delete(context.Background(), 7, 3)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != entities.CategoryDeleted {
		t.Errorf("result = %q, want %q", got, entities.CategoryDeleted)
	}
	if repo.callCount("Archive") != 0 {
		t.Error("the category was archived, want a real delete only")
	}
}

func TestCategoryDelete_ArchivesUsedCategory(t *testing.T) { // C1 x D2 x A1
	repo := newCategoryRepo()
	repo.cat = ownCategory(3, entities.Expense, "Gym")
	repo.deleteErr = entities.ErrCategoryInUse
	svc := NewCategoryService(repo)

	got, err := svc.Delete(context.Background(), 7, 3)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != entities.CategoryArchived {
		t.Errorf("result = %q, want %q", got, entities.CategoryArchived)
	}
	if repo.callCount("Archive") != 1 || repo.gotUserID != 7 || repo.gotID != 3 {
		t.Errorf("Archive calls = %d, userID %d, id %d; want 1, 7, 3", repo.callCount("Archive"), repo.gotUserID, repo.gotID)
	}
}

func TestCategoryDelete_SystemCategoryIsRefused(t *testing.T) { // C2
	repo := newCategoryRepo()
	repo.cat = systemCategory(3, entities.Expense, "Food")
	svc := NewCategoryService(repo)

	got, err := svc.Delete(context.Background(), 7, 3)

	if !errors.Is(err, entities.ErrSystemCategory) {
		t.Fatalf("error = %v, want %v", err, entities.ErrSystemCategory)
	}
	if got != "" {
		t.Errorf("result = %q, want empty", got)
	}
	if repo.callCount("Delete") != 0 || repo.callCount("Archive") != 0 {
		t.Errorf("nothing should be deleted or archived, calls: %v", repo.calls)
	}
}

func TestCategoryDelete_OtherErrorIsReturned(t *testing.T) { // D3
	repo := newCategoryRepo()
	repo.cat = ownCategory(3, entities.Expense, "Gym")
	repo.deleteErr = errBoom
	svc := NewCategoryService(repo)

	got, err := svc.Delete(context.Background(), 7, 3)

	if !errors.Is(err, errBoom) {
		t.Fatalf("error = %v, want %v", err, errBoom)
	}
	if got != "" {
		t.Errorf("result = %q, want empty", got)
	}
	if repo.callCount("Archive") != 0 {
		t.Error("the category was archived after an unexpected error")
	}
}

func TestCategoryDelete_ArchiveErrorIsReturned(t *testing.T) { // D2 x A2
	repo := newCategoryRepo()
	repo.cat = ownCategory(3, entities.Expense, "Gym")
	repo.deleteErr = entities.ErrCategoryInUse
	repo.archiveErr = errBoom
	svc := NewCategoryService(repo)

	got, err := svc.Delete(context.Background(), 7, 3)

	if !errors.Is(err, errBoom) {
		t.Fatalf("error = %v, want %v", err, errBoom)
	}
	if got != "" {
		t.Errorf("result = %q, want empty (the category was not archived)", got)
	}
}

// TestRestore: 4 frames (TSL 2.7)
func TestCategoryRestore_RestoresArchivedCategory(t *testing.T) { // C1 x L1
	repo := newCategoryRepo()
	repo.cat = ownArchivedCategory(4, entities.Expense, "Gym")
	repo.restored = ownCategory(4, entities.Expense, "Gym")
	svc := NewCategoryService(repo)

	got, err := svc.Restore(context.Background(), 7, 4)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != repo.restored {
		t.Errorf("got %+v, want %+v", got, repo.restored)
	}
	if repo.callCount("Restore") != 1 || repo.gotUserID != 7 || repo.gotID != 4 {
		t.Errorf("Restore calls = %d, userID %d, id %d; want 1, 7, 4", repo.callCount("Restore"), repo.gotUserID, repo.gotID)
	}
}

func TestCategoryRestore_AlreadyActiveIsReturnedAsItIs(t *testing.T) { // C2
	repo := newCategoryRepo()
	repo.cat = ownCategory(4, entities.Expense, "Gym")
	svc := NewCategoryService(repo)

	got, err := svc.Restore(context.Background(), 7, 4)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != repo.cat {
		t.Errorf("got %+v, want %+v", got, repo.cat)
	}
	if repo.callCount("Restore") != 0 || repo.callCount("CountActive") != 0 {
		t.Errorf("nothing should be restored or counted, calls: %v", repo.calls)
	}
}

func TestCategoryRestore_SystemCategoryIsRefused(t *testing.T) { // C3
	repo := newCategoryRepo()
	repo.cat = systemCategory(4, entities.Expense, "Food")
	svc := NewCategoryService(repo)

	got, err := svc.Restore(context.Background(), 7, 4)

	if !errors.Is(err, entities.ErrSystemCategory) {
		t.Fatalf("error = %v, want %v", err, entities.ErrSystemCategory)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if repo.callCount("Restore") != 0 {
		t.Error("a system category was restored")
	}
}

func TestCategoryRestore_AtTheLimitIsRefused(t *testing.T) { // L2
	repo := newCategoryRepo()
	repo.cat = ownArchivedCategory(4, entities.Expense, "Gym")
	repo.count = 20
	svc := NewCategoryService(repo)

	got, err := svc.Restore(context.Background(), 7, 4)

	if !errors.Is(err, entities.ErrCategoryLimit) {
		t.Fatalf("error = %v, want %v", err, entities.ErrCategoryLimit)
	}
	if got.ID != 0 {
		t.Errorf("got %+v, want an empty category", got)
	}
	if repo.callCount("Restore") != 0 {
		t.Error("a category was restored at the limit")
	}
}
