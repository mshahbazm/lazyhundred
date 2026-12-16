package models

import (
	"encoding/json"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/pg"
)

// EmployerMerge is a row of crawl.employer_merges.
type EmployerMerge struct {
	ID             uuid.UUID                `json:"id" db:"id,default"`
	FromID         uuid.UUID                `json:"fromId" db:"from_id"`
	IntoID         uuid.UUID                `json:"intoId" db:"into_id"`
	Website        *string                  `json:"website" db:"website"`
	Reason         string                   `json:"reason" db:"reason"`
	FromEmployer   db.JSON[json.RawMessage] `json:"fromEmployer" db:"from_employer"`
	FeedIds        pg.UUIDs                 `json:"feedIds" db:"feed_ids"`
	SiteIds        pg.UUIDs                 `json:"siteIds" db:"site_ids"`
	ApplicationIds pg.UUIDs                 `json:"applicationIds" db:"application_ids"`
	Jobs           int32                    `json:"jobs" db:"jobs"`
	CreatedAt      time.Time                `json:"createdAt" db:"created_at"`
}

func (EmployerMerge) TableName() string { return "crawl.employer_merges" }
