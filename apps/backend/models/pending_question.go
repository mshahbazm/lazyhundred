package models

import (
	"time"
	"uuid"

	"app/pg"
)

// PendingQuestion is a row of app.pending_questions.
type PendingQuestion struct {
	ID           uuid.UUID   `json:"id" db:"id,default"`
	UserID       uuid.UUID   `json:"userId" db:"user_id"`
	Question     string      `json:"question" db:"question"`
	QuestionNorm string      `json:"questionNorm" db:"question_norm"`
	FieldContext *string     `json:"fieldContext" db:"field_context"`
	JobURL       *string     `json:"jobUrl" db:"job_url"`
	CreatedAt    time.Time   `json:"createdAt" db:"created_at"`
	UpdatedAt    time.Time   `json:"updatedAt" db:"updated_at"`
	Type         *string     `json:"type" db:"type"`
	Options      *pg.Strings `json:"options" db:"options"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (PendingQuestion) TableName() string { return "app.pending_questions" }
