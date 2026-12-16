package models

import (
	"time"
	"uuid"

	"app/pg"
)

// Site is a row of crawl.sites.
type Site struct {
	ID         uuid.UUID  `json:"id" db:"id,default"`
	Domain     string     `json:"domain" db:"domain"`
	EmployerID *uuid.UUID `json:"employerId" db:"employer_id"`
	CheckedAt  time.Time  `json:"checkedAt" db:"checked_at"`
	CareersURL *string    `json:"careersUrl" db:"careers_url"`
	Found      pg.Strings `json:"found" db:"found,default"`
	Pages      int32      `json:"pages" db:"pages,default"`
	Error      *string    `json:"error" db:"error"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt  time.Time  `json:"updatedAt" db:"updated_at"`

	Employer *Employer `json:"employer,omitzero" model:"belongs_to"`
}

func (Site) TableName() string { return "crawl.sites" }
