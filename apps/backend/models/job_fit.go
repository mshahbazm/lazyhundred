package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/pg"
)

// JobFit is a row of app.job_fits: one person's fit for one job at one depth
// (package fit).
type JobFit struct {
	ID     uuid.UUID  `json:"id" db:"id,default"`
	UserID uuid.UUID  `json:"userId" db:"user_id"`
	JobID  *uuid.UUID `json:"jobId" db:"job_id"`
	// JobKey is "job:<id>" for a directory job, else the page's key.
	JobKey string `json:"jobKey" db:"job_key"`
	// Depth is "quick" or "full".
	Depth string `json:"depth" db:"depth"`
	// Status is "rating" while our AI works on it (fit.Rating), then "done" or "failed".
	Status string `json:"status" db:"status"`
	// Failure is the API error code a failed rating ended with.
	Failure      *string                   `json:"failure" db:"failure"`
	Score        *int16                    `json:"score" db:"score"`
	Verdict      *string                   `json:"verdict" db:"verdict"`
	Strengths    pg.Strings                `json:"strengths" db:"strengths,default"`
	Gaps         pg.Strings                `json:"gaps" db:"gaps,default"`
	Requirements db.JSON[[]FitRequirement] `json:"requirements" db:"requirements,default"`
	// ProfileHash and JobHash are what the rating read: a done fit is current while both match.
	ProfileHash string    `json:"-" db:"profile_hash"`
	JobHash     string    `json:"-" db:"job_hash"`
	CreatedAt   time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time `json:"updatedAt" db:"updated_at"`
}

func (JobFit) TableName() string { return "app.job_fits" }

// FitRequirement is one requirement of a full fit, as stored and as the API
// answers it (fit.Requirement).
type FitRequirement struct {
	Requirement string   `json:"requirement"`
	MustHave    bool     `json:"mustHave"`
	Relevance   string   `json:"relevance"`
	Score       int      `json:"score"`
	Evidence    []string `json:"evidence"`
	Commentary  string   `json:"commentary"`
	NotShown    bool     `json:"notShown"`
}
