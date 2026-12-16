package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/pg"
	"app/posting"
)

// Job is a row of app.jobs.
type Job struct {
	ID                 uuid.UUID                `json:"id" db:"id,default"`
	FeedID             uuid.UUID                `json:"feedId" db:"feed_id"`
	Identifier         string                   `json:"identifier" db:"identifier"`
	EmployerID         *uuid.UUID               `json:"employerId" db:"employer_id"`
	HiringFor          *string                  `json:"hiringFor" db:"hiring_for"`
	Fingerprint        *string                  `json:"fingerprint" db:"fingerprint"`
	Title              string                   `json:"title" db:"title"`
	Description        string                   `json:"description" db:"description,default"`
	Language           *string                  `json:"language" db:"language"`
	URL                string                   `json:"url" db:"url"`
	ApplyURL           *string                  `json:"applyUrl" db:"apply_url"`
	DatePosted         *time.Time               `json:"datePosted" db:"date_posted"`
	ValidThrough       *time.Time               `json:"validThrough" db:"valid_through"`
	EmploymentType     pg.Strings               `json:"employmentType" db:"employment_type,default"`
	SalaryMin          *float64                 `json:"salaryMin" db:"salary_min"`
	SalaryMax          *float64                 `json:"salaryMax" db:"salary_max"`
	SalaryCurrency     *string                  `json:"salaryCurrency" db:"salary_currency"`
	SalaryUnit         *posting.SalaryUnit      `json:"salaryUnit" db:"salary_unit"`
	WorkplaceType      *posting.WorkplaceType   `json:"workplaceType" db:"workplace_type"`
	Category           *posting.Category        `json:"category" db:"category"`
	Seniority          *posting.Seniority       `json:"seniority" db:"seniority"`
	ApplicantLocations pg.Strings               `json:"applicantLocations" db:"applicant_locations,default"`
	Locations          db.JSON[[]posting.Place] `json:"locations" db:"locations,default"`
	WorkHours          *string                  `json:"workHours" db:"work_hours"`
	Department         *string                  `json:"department" db:"department"`
	Industry           *string                  `json:"industry" db:"industry"`
	Skills             pg.Strings               `json:"skills" db:"skills,default"`
	RequiredLanguages  pg.Strings               `json:"requiredLanguages" db:"required_languages,default"`
	PreferredLanguages pg.Strings               `json:"preferredLanguages" db:"preferred_languages,default"`
	Status             posting.Status           `json:"status" db:"status,default"`
	FirstSeenAt        time.Time                `json:"firstSeenAt" db:"first_seen_at,default"`
	LastSeenAt         time.Time                `json:"lastSeenAt" db:"last_seen_at,default"`
	MissedChecks       int32                    `json:"missedChecks" db:"missed_checks,default"`
	ClosedAt           *time.Time               `json:"closedAt" db:"closed_at"`
	ContentHash        string                   `json:"contentHash" db:"content_hash"`
	CreatedAt          time.Time                `json:"createdAt" db:"created_at"`
	UpdatedAt          time.Time                `json:"updatedAt" db:"updated_at"`
	VisaSponsorship    *posting.VisaSponsorship `json:"visaSponsorship" db:"visa_sponsorship"`
	ExperienceYears    *int16                   `json:"experienceYears" db:"experience_years"`
	EducationLevel     *posting.EducationLevel  `json:"educationLevel" db:"education_level"`
	ListingHash        *string                  `json:"listingHash" db:"listing_hash"`
	Stated             *db.JSON[posting.Stated] `json:"stated" db:"stated"`
	RepostOf           *uuid.UUID               `json:"repostOf" db:"repost_of"`
	PreExisting        *bool                    `json:"preExisting" db:"pre_existing"`
	ReopenedAt         *time.Time               `json:"reopenedAt" db:"reopened_at"`

	Feed     *Feed     `json:"feed,omitzero" model:"belongs_to"`
	Employer *Employer `json:"employer,omitzero" model:"belongs_to"`
}

func (Job) TableName() string { return "app.jobs" }
