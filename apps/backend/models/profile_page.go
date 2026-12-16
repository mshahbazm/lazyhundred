package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"
)

// ProfilePage is a row of app.profile_pages: the person's public page.
type ProfilePage struct {
	ID          uuid.UUID                `json:"id" db:"id,default"`
	UserID      uuid.UUID                `json:"userId" db:"user_id"`
	Handle      string                   `json:"handle" db:"handle"`
	Published   bool                     `json:"published" db:"published,default"`
	Show        db.JSON[map[string]bool] `json:"show" db:"show,default"`
	Template    *string                  `json:"template" db:"template"`
	PublishedAt *time.Time               `json:"publishedAt" db:"published_at"`
	CreatedAt   time.Time                `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time                `json:"updatedAt" db:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (ProfilePage) TableName() string { return "app.profile_pages" }
