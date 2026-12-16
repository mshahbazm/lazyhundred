package models

import (
	"time"
	"uuid"

	"go.laravel.com/date"

	"app/pg"
)

// AuditRun is a row of crawl.audit_runs.
type AuditRun struct {
	ID         uuid.UUID   `json:"id" db:"id,default"`
	Day        date.Date   `json:"day" db:"day"`
	Only       *pg.Strings `json:"only" db:"only"`
	StartedAt  time.Time   `json:"startedAt" db:"started_at,default"`
	FinishedAt *time.Time  `json:"finishedAt" db:"finished_at"`
	Jobs       int32       `json:"jobs" db:"jobs,default"`
	Checked    int32       `json:"checked" db:"checked,default"`
	Requests   int32       `json:"requests" db:"requests,default"`
	Cut        bool        `json:"cut" db:"cut,default"`

	Results []AuditResult `json:"results,omitzero" model:"has_many,foreign_key=run_id"`
}

func (AuditRun) TableName() string { return "crawl.audit_runs" }
