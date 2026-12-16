package models

import (
	"time"
	"uuid"
)

// JoinKind is what decided that a board belongs to an employer, or that two
// employers are one.
type JoinKind string

const (
	JoinWebsite JoinKind = "website"
	JoinTenant  JoinKind = "tenant"
	JoinRefused JoinKind = "refused"
	JoinMerge   JoinKind = "merge"
	JoinSplit   JoinKind = "split"
	JoinUnmerge JoinKind = "unmerge"
	JoinRetired JoinKind = "retired"
)

// EmployerJoin is a row of crawl.employer_joins.
type EmployerJoin struct {
	ID           uuid.UUID  `json:"id" db:"id,default"`
	Kind         JoinKind   `json:"kind" db:"kind"`
	FeedID       *uuid.UUID `json:"feedId" db:"feed_id"`
	EmployerID   uuid.UUID  `json:"employerId" db:"employer_id"`
	OtherID      *uuid.UUID `json:"otherId" db:"other_id"`
	Evidence     *string    `json:"evidence" db:"evidence"`
	BoardName    *string    `json:"boardName" db:"board_name"`
	EmployerName *string    `json:"employerName" db:"employer_name"`
	Reason       string     `json:"reason" db:"reason"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
}

func (EmployerJoin) TableName() string { return "crawl.employer_joins" }
