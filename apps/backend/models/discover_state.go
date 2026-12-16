package models

import (
	"encoding/json"
	"time"

	"go.laravel.com/db"
)

// DiscoverState is a row of crawl.discover_state.
type DiscoverState struct {
	ID             string                    `json:"job" db:"job"`
	Cursor         *db.JSON[json.RawMessage] `json:"cursor" db:"cursor"`
	NextRunAt      time.Time                 `json:"nextRunAt" db:"next_run_at"`
	LastStartedAt  *time.Time                `json:"lastStartedAt" db:"last_started_at"`
	LastFinishedAt *time.Time                `json:"lastFinishedAt" db:"last_finished_at"`
	LastFound      *int32                    `json:"lastFound" db:"last_found"`
	LastNew        *int32                    `json:"lastNew" db:"last_new"`
	LastError      *string                   `json:"lastError" db:"last_error"`
	Note           *string                   `json:"note" db:"note"`
	WaitingFor     *string                   `json:"waitingFor" db:"waiting_for"`
	Failures       int32                     `json:"failures" db:"failures,default"`
	CreatedAt      time.Time                 `json:"createdAt" db:"created_at"`
	UpdatedAt      time.Time                 `json:"updatedAt" db:"updated_at"`
}

func (DiscoverState) TableName() string { return "crawl.discover_state" }
