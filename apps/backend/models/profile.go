package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/pg"
	"app/profile"
)

// Profile is a row of app.profiles: the person's profile document, plus the
// columns the admin area lists (copied out of it on save).
type Profile struct {
	ID              uuid.UUID                `json:"id" db:"id,default"`
	UserID          uuid.UUID                `json:"userId" db:"user_id"`
	Data            db.JSON[profile.Profile] `json:"data" db:"data"`
	Version         int32                    `json:"version" db:"version,default"`
	Headline        *string                  `json:"headline" db:"headline"`
	Country         *string                  `json:"country" db:"country"`
	City            *string                  `json:"city" db:"city"`
	YearsExperience *float64                 `json:"yearsExperience" db:"years_experience"`
	Skills          pg.Strings               `json:"skills" db:"skills,default"`
	Categories      pg.Strings               `json:"categories" db:"categories,default"`
	OpenToWork      bool                     `json:"openToWork" db:"open_to_work,default"`
	CreatedAt       time.Time                `json:"createdAt" db:"created_at"`
	UpdatedAt       time.Time                `json:"updatedAt" db:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (Profile) TableName() string { return "app.profiles" }
