package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/company"
	"app/pg"
	"app/posting"
)

// Employer is a row of app.employers.
type Employer struct {
	ID               uuid.UUID                 `json:"id" db:"id,default"`
	Name             string                    `json:"name" db:"name"`
	Website          *string                   `json:"website" db:"website"`
	LogoURL          *string                   `json:"logoUrl" db:"logo_url"`
	Kind             company.Kind              `json:"kind" db:"kind,default"`
	Industry         *company.Industry         `json:"industry" db:"industry"`
	HQCountry        *string                   `json:"hqCountry" db:"hq_country"`
	Size             *company.Size             `json:"size" db:"size"`
	FocusCategories  pg.Strings                `json:"focusCategories" db:"focus_categories,default"`
	HiresFrom        pg.Strings                `json:"hiresFrom" db:"hires_from,default"`
	CreatedAt        time.Time                 `json:"createdAt" db:"created_at"`
	UpdatedAt        time.Time                 `json:"updatedAt" db:"updated_at"`
	HQCity           *string                   `json:"hqCity" db:"hq_city"`
	LogoSource       *company.LogoSource       `json:"logoSource" db:"logo_source"`
	Description      *string                   `json:"description" db:"description"`
	Links            db.JSON[company.Links]    `json:"links" db:"links,default"`
	FoundedYear      *int16                    `json:"foundedYear" db:"founded_year"`
	EmployeeCount    *int32                    `json:"employeeCount" db:"employee_count"`
	Address          *db.JSON[company.Address] `json:"address" db:"address"`
	SizeSource       *company.SizeSource       `json:"sizeSource" db:"size_source"`
	HomepageReadAt   *time.Time                `json:"homepageReadAt" db:"homepage_read_at"`
	HomepageError    *string                   `json:"homepageError" db:"homepage_error"`
	OpenJobs         int32                     `json:"openJobs" db:"open_jobs,default"`
	NewJobs30d       int32                     `json:"newJobs30d" db:"new_jobs_30d,default"`
	RemotePercent    *int16                    `json:"remotePercent" db:"remote_percent"`
	PayMin           *float64                  `json:"payMin" db:"pay_min"`
	PayMax           *float64                  `json:"payMax" db:"pay_max"`
	PayCurrency      *string                   `json:"payCurrency" db:"pay_currency"`
	PayUnit          *posting.SalaryUnit       `json:"payUnit" db:"pay_unit"`
	ATSSources       pg.Strings                `json:"atsSources" db:"ats_sources,default"`
	FactsAt          *time.Time                `json:"factsAt" db:"facts_at"`
	IndustryAt       *time.Time                `json:"industryAt" db:"industry_at"`
	IndustryKey      *string                   `json:"industryKey" db:"industry_key"`
	IndustryFailures int16                     `json:"industryFailures" db:"industry_failures,default"`
	IndustryError    *string                   `json:"industryError" db:"industry_error"`
	DuplicatePercent *int16                    `json:"duplicatePercent" db:"duplicate_percent"`

	Jobs  []Job  `json:"jobs,omitzero" model:"has_many"`
	Feeds []Feed `json:"feeds,omitzero" model:"has_many"`
}

func (Employer) TableName() string { return "app.employers" }
