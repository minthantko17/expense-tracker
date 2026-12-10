package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"expense-tracker/internal/domain/entities"
)

const (
	maxCategoryNameLength = 30
	maxCustomCategories   = 20
)

type categoryRepository interface {
	List(ctx context.Context, userID int64, typ entities.Type, includeArchived bool) ([]entities.Category, error)
	GetByID(ctx context.Context, userID, id int64) (entities.Category, error)
	FindByName(ctx context.Context, userID int64, typ entities.Type, name string) (entities.Category, error)
	CountActive(ctx context.Context, userID int64) (int, error)
	Create(ctx context.Context, userID int64, typ entities.Type, name string) (entities.Category, error)
	Rename(ctx context.Context, userID, id int64, name string) (entities.Category, error)
	Delete(ctx context.Context, userID, id int64) error
	Archive(ctx context.Context, userID, id int64) error
	Restore(ctx context.Context, userID, id int64) (entities.Category, error)
}

type CategoryService struct {
	repo categoryRepository
}

func NewCategoryService(repo categoryRepository) *CategoryService {
	return &CategoryService{repo: repo}
}

func (s *CategoryService) List(
	ctx context.Context,
	userID int64,
	transactionType entities.Type,
	includeArchived bool,
) ([]entities.Category, error) {
	if transactionType != "" && !transactionType.IsValid() {
		return nil, &entities.ValidationError{Message: "type must be 'income' or 'expense'"}
	}
	return s.repo.List(ctx, userID, transactionType, includeArchived)
}

func (s *CategoryService) Create(
	ctx context.Context,
	userID int64,
	transactionType entities.Type,
	name string,
) (entities.Category, error) {
	if !transactionType.IsValid() {
		return entities.Category{}, &entities.ValidationError{Message: "type must be 'income' or 'expense'"}
	}

	name, err := validateCategoryName(name) //return trimmed
	if err != nil {
		return entities.Category{}, err
	}

	existing, err := s.repo.FindByName(ctx, userID, transactionType, name)
	switch {
	case err == nil && !existing.IsSystem() && existing.IsArchived():
		// recreating soft deleted category -> restore soft deleted (archived) category
		if err := s.checkLimit(ctx, userID); err != nil {
			return entities.Category{}, err
		}
		return s.repo.Restore(ctx, userID, existing.ID)
	case err == nil:
		// system category or duplicate to active category
		return entities.Category{}, entities.ErrCategoryNameTaken
	case !errors.Is(err, entities.ErrCategoryNotFound):
		return entities.Category{}, err
	}

	if err := s.checkLimit(ctx, userID); err != nil {
		return entities.Category{}, err
	}
	return s.repo.Create(ctx, userID, transactionType, name)
}

// NOTE: should implement Update later if there are more fields like icon, colors, etc. in category.
func (s *CategoryService) Rename(
	ctx context.Context,
	userID, id int64,
	newName string,
) (entities.Category, error) {
	name, err := validateCategoryName(newName) //return trimmed name
	if err != nil {
		return entities.Category{}, err
	}

	c, err := s.editable(ctx, userID, id) // return category
	if err != nil {
		return entities.Category{}, err
	}

	if c.IsArchived() {
		return entities.Category{}, entities.ErrCategoryArchived
	}

	// Name must not conflict with system category
	other, err := s.repo.FindByName(ctx, userID, c.Type, name)
	if err == nil && other.ID != c.ID {
		return entities.Category{}, entities.ErrCategoryNameTaken
	}
	if err != nil && !errors.Is(err, entities.ErrCategoryNotFound) {
		return entities.Category{}, err
	}
	return s.repo.Rename(ctx, userID, id, name)
}

func (s *CategoryService) Delete(
	ctx context.Context,
	userID, id int64,
) (entities.DeleteResult, error) {
	if _, err := s.editable(ctx, userID, id); err != nil {
		return "", err
	}

	err := s.repo.Delete(ctx, userID, id)
	// soft delete (archive) if category is used by transactions
	if errors.Is(err, entities.ErrCategoryInUse) {
		if err := s.repo.Archive(ctx, userID, id); err != nil {
			return "", err
		}
		return entities.CategoryArchived, nil
	}
	if err != nil {
		return "", err
	}

	return entities.CategoryDeleted, nil
}

func (s *CategoryService) Restore(
	ctx context.Context,
	userID, id int64,
) (entities.Category, error) {
	c, err := s.editable(ctx, userID, id)
	if err != nil {
		return entities.Category{}, err
	}
	if !c.IsArchived() {
		return c, nil //already active
	}
	if err := s.checkLimit(ctx, userID); err != nil {
		return entities.Category{}, err
	}
	return s.repo.Restore(ctx, userID, id)
}

// Loads category that user may change. Must be owned category and must NOT be a system category.
func (s *CategoryService) editable(ctx context.Context, userID, id int64) (entities.Category, error) {
	c, err := s.repo.GetByID(ctx, userID, id)
	if err != nil {
		return entities.Category{}, err
	}
	if c.IsSystem() {
		return entities.Category{}, entities.ErrSystemCategory
	}
	return c, nil
}

func (s *CategoryService) checkLimit(ctx context.Context, userID int64) error {
	n, err := s.repo.CountActive(ctx, userID)
	if err != nil {
		return err
	}
	if n >= maxCustomCategories {
		return entities.ErrCategoryLimit
	}
	return nil
}

func validateCategoryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", &entities.ValidationError{Message: "name is required"}
	case utf8.RuneCountInString(name) > maxCategoryNameLength:
		return "", &entities.ValidationError{Message: fmt.Sprintf("name must be at most %d characters", maxCategoryNameLength)}
	case strings.ContainsFunc(name, unicode.IsControl): // check control chars like \n \t \r \x00
		return "", &entities.ValidationError{Message: "name must not contain control characters"}
	}
	return name, nil
}
