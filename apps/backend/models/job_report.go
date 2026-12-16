package models

import (
	"time"
	"uuid"
)

// JobReport is a row of app.job_reports.
type JobReport struct {
	ID         uuid.UUID  `json:"id" db:"id,default"`
	JobID      uuid.UUID  `json:"jobId" db:"job_id"`
	UserID     *uuid.UUID `json:"userId" db:"user_id"`
	Reason     string     `json:"reason" db:"reason"`
	Note       *string    `json:"note" db:"note"`
	ResolvedAt *time.Time `json:"resolvedAt" db:"resolved_at"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
	Job  *Job  `json:"job,omitzero" model:"belongs_to"`
}

func (JobReport) TableName() string { return "app.job_reports" }
