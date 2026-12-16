package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/apply"
)

// JobForm is a row of app.job_forms: a job's application form as last read
// from its ATS, shared by everyone who prepares the job (forms.ForJob). Keyed
// by job_id (no id of its own): read with db.Select.
type JobForm struct {
	JobID uuid.UUID `json:"jobId" db:"job_id"`
	// Outcome is "read" or "unsupported" (nothing to read ahead of time).
	Outcome   string                    `json:"outcome" db:"outcome"`
	Questions db.JSON[[]apply.Question] `json:"questions" db:"questions,default"`
	ReadAt    time.Time                 `json:"readAt" db:"read_at"`
}

func (JobForm) TableName() string { return "app.job_forms" }
