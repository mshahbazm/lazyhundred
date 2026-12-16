package models

import (
	"time"
	"uuid"

	"app/posting"
)

// FeedStatus is a board's crawl state: active boards are checked; moved
// ones 404'd on their ATS and are re-checked monthly; dead ones kept failing.
type FeedStatus string

const (
	FeedActive FeedStatus = "active"
	FeedMoved  FeedStatus = "moved"
	FeedDead   FeedStatus = "dead"
)

// Feed is a row of crawl.feeds.
type Feed struct {
	ID              uuid.UUID   `json:"id" db:"id,default"`
	Source          posting.ATS `json:"source" db:"source"`
	Slug            string      `json:"slug" db:"slug"`
	EmployerID      *uuid.UUID  `json:"employerId" db:"employer_id"`
	Name            *string     `json:"name" db:"name"`
	Status          FeedStatus  `json:"status" db:"status,default"`
	IntervalMinutes *int32      `json:"intervalMinutes" db:"interval_minutes"`
	NextCheckAt     time.Time   `json:"nextCheckAt" db:"next_check_at,default"`
	LastCheckedAt   *time.Time  `json:"lastCheckedAt" db:"last_checked_at"`
	LastChangedAt   *time.Time  `json:"lastChangedAt" db:"last_changed_at"`
	Failures        int32       `json:"failures" db:"failures,default"`
	LastError       *string     `json:"lastError" db:"last_error"`
	FoundVia        string      `json:"foundVia" db:"found_via,default"`
	OpenJobs        int32       `json:"openJobs" db:"open_jobs,default"`
	CreatedAt       time.Time   `json:"createdAt" db:"created_at"`
	UpdatedAt       time.Time   `json:"updatedAt" db:"updated_at"`
	LastOkAt        *time.Time  `json:"lastOkAt" db:"last_ok_at"`
	ListETag        *string     `json:"listEtag" db:"list_etag"`
	CatchingUp      bool        `json:"catchingUp" db:"catching_up,default"`

	Employer *Employer `json:"employer,omitzero" model:"belongs_to"`
	Jobs     []Job     `json:"jobs,omitzero" model:"has_many"`
}

func (Feed) TableName() string { return "crawl.feeds" }
