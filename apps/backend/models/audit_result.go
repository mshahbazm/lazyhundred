package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/pg"
	"app/posting"
)

// AuditResult is a row of crawl.audit_results.
type AuditResult struct {
	ID        uuid.UUID               `json:"id" db:"id,default"`
	RunID     uuid.UUID               `json:"runId" db:"run_id"`
	Source    posting.ATS             `json:"source" db:"source"`
	FeedID    uuid.UUID               `json:"feedId" db:"feed_id"`
	JobID     uuid.UUID               `json:"jobId" db:"job_id"`
	Sample    string                  `json:"sample" db:"sample"`
	Verdict   string                  `json:"verdict" db:"verdict"`
	Fields    pg.Strings              `json:"fields" db:"fields,default"`
	Detail    db.JSON[map[string]any] `json:"detail" db:"detail"`
	CheckedAt time.Time               `json:"checkedAt" db:"checked_at,default"`

	Run *AuditRun `json:"run,omitzero" model:"belongs_to,foreign_key=run_id"`
}

func (AuditResult) TableName() string { return "crawl.audit_results" }
