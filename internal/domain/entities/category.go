package entities

import "time"

type Category struct {
	ID         int64      `json:"id"`
	UserID     *int64     `json:"-"` //used * to allow nil (nil UserID = system predefined category)
	Type       Type       `json:"type"`
	Name       string     `json:"name"`
	ArchivedAt *time.Time `json:"archived_at"` //initial nil
	CreatedAt  time.Time  `json:"created_at"`
}

func (c Category) IsSystem() bool { return c.UserID == nil }

func (c Category) IsArchived() bool { return c.ArchivedAt != nil }

// To distinguish real deletion or soft delete(archived)
type DeleteResult string

const (
	CategoryDeleted  DeleteResult = "deleted"
	CategoryArchived DeleteResult = "archived"
)

// Request body for creating category
type CategoryInput struct {
	Type Type   `json:"type"`
	Name string `json:"name"`
}

// Request body to update category
type CategoryUpdateInput struct {
	Name string `json:"name"`
}
