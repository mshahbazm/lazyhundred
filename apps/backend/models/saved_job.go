package models

import (
	"time"
	"uuid"
)

// SavedJob is a row of app.saved_jobs.
type SavedJob struct {
	ID        uuid.UUID  `json:"id" db:"id,default"`
	UserID    uuid.UUID  `json:"userId" db:"user_id"`
	JobID     *uuid.UUID `json:"jobId" db:"job_id"`
	URL       string     `json:"url" db:"url"`
	URLKey    string     `json:"urlKey" db:"url_key"`
	Title     *string    `json:"title" db:"title"`
	Company   *string    `json:"company" db:"company"`
	Status    string     `json:"status" db:"status,default"`
	CreatedAt time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time  `json:"updatedAt" db:"updated_at"`
	JobKey    string     `json:"jobKey" db:"job_key"`

	User *User `json:"user,omitzero" model:"belongs_to"`
	Job  *Job  `json:"job,omitzero" model:"belongs_to"`
}

func (SavedJob) TableName() string { return "app.saved_jobs" }
