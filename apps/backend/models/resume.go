package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/pg"
)

// Resume is a row of app.resumes.
type Resume struct {
	ID           uuid.UUID                `json:"id" db:"id,default"`
	UserID       uuid.UUID                `json:"userId" db:"user_id"`
	Label        string                   `json:"label" db:"label"`
	Source       string                   `json:"source" db:"source"`
	FileKey      *string                  `json:"fileKey" db:"file_key"`
	FileName     *string                  `json:"fileName" db:"file_name"`
	SizeBytes    *int32                   `json:"sizeBytes" db:"size_bytes"`
	Text         *string                  `json:"text" db:"text"`
	TextRedacted *string                  `json:"textRedacted" db:"text_redacted"`
	Content      *db.JSON[map[string]any] `json:"content" db:"content"`
	JobID        *uuid.UUID               `json:"jobId" db:"job_id"`
	TemplateID   *string                  `json:"templateId" db:"template_id"`
	RebuiltFrom  *uuid.UUID               `json:"rebuiltFrom" db:"rebuilt_from"`
	Tags         pg.Strings               `json:"tags" db:"tags,default"`
	IsDefault    bool                     `json:"isDefault" db:"is_default,default"`
	Status       *string                  `json:"status" db:"status"`
	Added        *db.JSON[map[string]any] `json:"added" db:"added"`
	AddedSeen    bool                     `json:"addedSeen" db:"added_seen,default"`
	CreatedAt    time.Time                `json:"createdAt" db:"created_at"`
	UpdatedAt    time.Time                `json:"updatedAt" db:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
	Job  *Job  `json:"job,omitzero" model:"belongs_to"`
}

func (Resume) TableName() string { return "app.resumes" }
