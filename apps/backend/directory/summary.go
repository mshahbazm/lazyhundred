package directory

import (
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/company"
	"app/pg"
	"app/plans"
	"app/posting"
)

// Summary is a job in a list: everything but the long text (JobSummary in
// packages/shared/src/contracts/jobs.ts).
type Summary struct {
	// Set on full listings that are still in the Pro window.
	EarlyAccessDays int       `json:"earlyAccessDays,omitzero"`
	ID              uuid.UUID `json:"id"`
	Title           string    `json:"title"`
	Employer        Employer  `json:"employer"`
	// HiringFor is the client's name, when an agency says who it hires for.
	HiringFor      *string                  `json:"hiringFor"`
	Category       *posting.Category        `json:"category"`
	Seniority      *posting.Seniority       `json:"seniority"`
	WorkplaceType  *posting.WorkplaceType   `json:"workplaceType"`
	EmploymentType []posting.EmploymentType `json:"employmentType"`
	// Salary is nil when the job names no pay.
	Salary *Salary `json:"salary"`
	// ApplicantLocations are ISO countries and region tokens; empty = the job doesn't say.
	ApplicantLocations []string        `json:"applicantLocations"`
	Locations          []posting.Place `json:"locations"`
	// RequiredLanguages are the spoken languages the job requires, and
	// PreferredLanguages the ones nice to have (ISO 639-1); empty = it doesn't say.
	RequiredLanguages  []string   `json:"requiredLanguages"`
	PreferredLanguages []string   `json:"preferredLanguages"`
	DatePosted         *time.Time `json:"datePosted"`
	FirstSeenAt        time.Time  `json:"firstSeenAt"`
	// UpdatedAt is when what the posting says last changed, not when we last saw it.
	UpdatedAt time.Time `json:"updatedAt"`
	// LongOpen is open more than 90 days (evergreen).
	LongOpen bool    `json:"longOpen"`
	Reposted bool    `json:"reposted"`
	URL      string  `json:"url"`
	ApplyURL *string `json:"applyUrl"`
	// Saved: the reader saved this job. Jobs they dismissed never appear in a list.
	Saved bool `json:"saved"`
	// Only for the dashboard's profile-ranked rows. Never sent to API clients.
	MatchedSkills []string `json:"-"`
}

// Employer is the company behind a job, short. ID is nil until we matched it.
type Employer struct {
	ID       *uuid.UUID        `json:"id"`
	Name     string            `json:"name"`
	LogoURL  *string           `json:"logoUrl"`
	Kind     company.Kind      `json:"kind"`
	Country  *string           `json:"country"`
	City     *string           `json:"city"`
	Industry *company.Industry `json:"industry"`
}

// Salary is a job's pay as the crawler cleaned it.
type Salary struct {
	Currency *string             `json:"currency"`
	Min      *float64            `json:"min"`
	Max      *float64            `json:"max"`
	Unit     *posting.SalaryUnit `json:"unit"`
}

// Detail is one job in full: GET /v1/jobs/{id}. Closed jobs stay readable.
type Detail struct {
	Summary
	Description  string         `json:"description"`
	WorkHours    *string        `json:"workHours"`
	Department   *string        `json:"department"`
	Language     *string        `json:"language"`
	Skills       []string       `json:"skills"`
	ValidThrough *time.Time     `json:"validThrough"`
	Status       posting.Status `json:"status"`
	// Company is nil while the job has no employer matched.
	Company *Company `json:"company"`
}

// Company is the company behind a job in full (CompanyProfile in
// packages/shared/src/contracts/companies.ts).
type Company struct {
	ID          uuid.UUID         `json:"id"`
	Name        string            `json:"name"`
	Website     *string           `json:"website"`
	LogoURL     *string           `json:"logoUrl"`
	Description *string           `json:"description"`
	Industry    *company.Industry `json:"industry"`
	Size        *CompanySize      `json:"size"`
	Employees   *int32            `json:"employeeCount"`
	FoundedYear *int16            `json:"foundedYear"`
	Country     *string           `json:"country"`
	City        *string           `json:"city"`
	Links       company.Links     `json:"links"`
	Focus       []string          `json:"focusCategories"`
	Hiring      Hiring            `json:"hiring"`
}

// CompanySize is a headcount band; Estimated when worked out from open jobs.
type CompanySize struct {
	Band      company.Size `json:"band"`
	Estimated bool         `json:"estimated"`
}

// Hiring is what the company's open jobs say now.
type Hiring struct {
	OpenJobs      int32       `json:"openJobs"`
	NewLast30Days int32       `json:"newLast30Days"`
	RemotePercent *int16      `json:"remotePercent"`
	Pay           *TypicalPay `json:"pay"`
}

// TypicalPay is the median advertised pay, in the currency and unit most of
// its jobs use.
type TypicalPay struct {
	Currency string             `json:"currency"`
	Unit     posting.SalaryUnit `json:"unit"`
	Min      *float64           `json:"min"`
	Max      *float64           `json:"max"`
}

// longOpenAfter: a job open longer is longOpen.
const longOpenAfter = 90 * day

// employerName is what we call an employer (company.NameSQL); without an
// employer, the board's name.
var employerName = "coalesce(" + company.NameSQL("e") + ", f.name, " + company.TidyBoardIDSQL("f.slug") + ")"

// boardColumns are all a dashboard row needs, including the cursor and badge inputs.
var boardColumns = strings.Join([]string{
	"j.id", "j.title", employerName + " as employer_name",
	"e.logo_url as employer_logo", "e.kind as employer_kind", "j.workplace_type",
	"j.salary_min", "j.salary_max", "j.salary_currency", "j.salary_unit",
	"j.applicant_locations", "j.locations", "j.date_posted", "j.first_seen_at", "j.closed_at", "j.repost_of",
}, ", ")

// The API, saved jobs and detail pages keep the full summary.
var summaryColumns = boardColumns + ", " + strings.Join([]string{
	"j.employer_id", mainT.companyCountry() + " as employer_country",
	company.CitySQL("e") + " as employer_city", "e.industry as employer_industry",
	"j.hiring_for", "j.category", "j.seniority", "j.employment_type",
	"j.required_languages", "j.preferred_languages", "j.updated_at", "j.url", "j.apply_url",
}, ", ")

// detailColumns add the text and the company.
var detailColumns = summaryColumns + ", " + strings.Join([]string{
	"j.description", "j.work_hours", "j.department", "j.language", "j.skills", "j.valid_through", "j.status",
	"e.website as company_website", "e.description as company_description", "e.size as company_size",
	"e.size_source as company_size_source", "e.employee_count as company_employees",
	"e.founded_year as company_founded", "e.links as company_links", "e.focus_categories as company_focus",
	"e.open_jobs as company_open_jobs", "e.new_jobs_30d as company_new_jobs",
	"e.remote_percent as company_remote_percent", "e.pay_min as company_pay_min", "e.pay_max as company_pay_max",
	"e.pay_currency as company_pay_currency", "e.pay_unit as company_pay_unit",
}, ", ")

// savedColumn says whether the reader saved the job; nobody saved none.
func savedColumn(r Reader) clause {
	if !r.somebody() {
		return cond("false as saved")
	}
	return cond("exists (select 1 from app.saved_jobs s where s.job_id = j.id and s.user_id = ? and s.status = 'saved') as saved", r.ID)
}

// selectSummaries is the jobs as summaries, before any condition.
func selectSummaries(r Reader) *db.Query {
	saved := savedColumn(r)
	columns := summaryColumns
	if r.board {
		columns = boardColumns
	}
	return mainT.from().SelectRaw(columns).SelectRaw(saved.sql, saved.args...)
}

func selectDetails(r Reader) *db.Query {
	saved := savedColumn(r)
	return mainT.from().SelectRaw(detailColumns).SelectRaw(saved.sql, saved.args...)
}

type summaryRow struct {
	ID                 uuid.UUID                `db:"id"`
	Title              string                   `db:"title"`
	EmployerID         *uuid.UUID               `db:"employer_id"`
	EmployerName       string                   `db:"employer_name"`
	EmployerLogo       *string                  `db:"employer_logo"`
	EmployerKind       *company.Kind            `db:"employer_kind"`
	EmployerCountry    *string                  `db:"employer_country"`
	EmployerCity       *string                  `db:"employer_city"`
	EmployerIndustry   *company.Industry        `db:"employer_industry"`
	HiringFor          *string                  `db:"hiring_for"`
	Category           *posting.Category        `db:"category"`
	Seniority          *posting.Seniority       `db:"seniority"`
	WorkplaceType      *posting.WorkplaceType   `db:"workplace_type"`
	EmploymentType     pg.Strings               `db:"employment_type"`
	SalaryMin          *float64                 `db:"salary_min"`
	SalaryMax          *float64                 `db:"salary_max"`
	SalaryCurrency     *string                  `db:"salary_currency"`
	SalaryUnit         *posting.SalaryUnit      `db:"salary_unit"`
	ApplicantLocations pg.Strings               `db:"applicant_locations"`
	RequiredLanguages  pg.Strings               `db:"required_languages"`
	PreferredLanguages pg.Strings               `db:"preferred_languages"`
	Locations          db.JSON[[]posting.Place] `db:"locations"`
	DatePosted         *time.Time               `db:"date_posted"`
	FirstSeenAt        time.Time                `db:"first_seen_at"`
	UpdatedAt          time.Time                `db:"updated_at"`
	ClosedAt           *time.Time               `db:"closed_at"`
	RepostOf           *uuid.UUID               `db:"repost_of"`
	URL                string                   `db:"url"`
	ApplyURL           *string                  `db:"apply_url"`
	Saved              bool                     `db:"saved"`
}

type detailRow struct {
	summaryRow
	Description          string                  `db:"description"`
	WorkHours            *string                 `db:"work_hours"`
	Department           *string                 `db:"department"`
	Language             *string                 `db:"language"`
	Skills               pg.Strings              `db:"skills"`
	ValidThrough         *time.Time              `db:"valid_through"`
	Status               posting.Status          `db:"status"`
	CompanyWebsite       *string                 `db:"company_website"`
	CompanyDescription   *string                 `db:"company_description"`
	CompanySize          *company.Size           `db:"company_size"`
	CompanySizeSource    *company.SizeSource     `db:"company_size_source"`
	CompanyEmployees     *int32                  `db:"company_employees"`
	CompanyFounded       *int16                  `db:"company_founded"`
	CompanyLinks         *db.JSON[company.Links] `db:"company_links"`
	CompanyFocus         pg.Strings              `db:"company_focus"`
	CompanyOpenJobs      *int32                  `db:"company_open_jobs"`
	CompanyNewJobs       *int32                  `db:"company_new_jobs"`
	CompanyRemotePercent *int16                  `db:"company_remote_percent"`
	CompanyPayMin        *float64                `db:"company_pay_min"`
	CompanyPayMax        *float64                `db:"company_pay_max"`
	CompanyPayCurrency   *string                 `db:"company_pay_currency"`
	CompanyPayUnit       *posting.SalaryUnit     `db:"company_pay_unit"`
}

// isLongOpen: open more than 90 days, counted from the earlier of its posting
// date and our first sighting (for a job already on its board when we found
// it the sighting is later than its start, so this only undercounts) to its
// closing, or now. Derived where it is read, never stored.
func isLongOpen(r summaryRow, now time.Time) bool {
	start := r.FirstSeenAt
	if r.DatePosted != nil && r.DatePosted.Before(start) {
		start = *r.DatePosted
	}
	end := now
	if r.ClosedAt != nil {
		end = *r.ClosedAt
	}
	return end.Sub(start) > longOpenAfter
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func (r summaryRow) salary() *Salary {
	if r.SalaryMin == nil && r.SalaryMax == nil {
		return nil
	}
	return &Salary{Currency: r.SalaryCurrency, Min: r.SalaryMin, Max: r.SalaryMax, Unit: r.SalaryUnit}
}

func (r summaryRow) postedAt() time.Time {
	if r.DatePosted != nil {
		return *r.DatePosted
	}
	return r.FirstSeenAt
}

func (r summaryRow) summary(now time.Time) Summary {
	kind := company.Unknown
	if r.EmployerKind != nil {
		kind = *r.EmployerKind
	}
	earlyDays := 0
	if r.ClosedAt == nil && r.postedAt().After(now.Add(-plans.FreeJobDelay)) {
		earlyDays = plans.EarlyAccessDays
	}
	types := make([]posting.EmploymentType, len(r.EmploymentType))
	for i, t := range r.EmploymentType {
		types[i] = posting.EmploymentType(t)
	}
	places := r.Locations.V
	if places == nil {
		places = []posting.Place{}
	}
	applicants := []string(r.ApplicantLocations)
	if applicants == nil {
		applicants = []string{}
	}
	return Summary{
		EarlyAccessDays: earlyDays,
		ID:              r.ID,
		Title:           r.Title,
		Employer: Employer{
			ID: r.EmployerID, Name: r.EmployerName, LogoURL: r.EmployerLogo, Kind: kind,
			Country: r.EmployerCountry, City: r.EmployerCity, Industry: company.Shown(r.EmployerIndustry),
		},
		HiringFor:          r.HiringFor,
		Category:           r.Category,
		Seniority:          r.Seniority,
		WorkplaceType:      r.WorkplaceType,
		EmploymentType:     types,
		Salary:             r.salary(),
		ApplicantLocations: applicants,
		Locations:          places,
		RequiredLanguages:  orEmpty(r.RequiredLanguages),
		PreferredLanguages: orEmpty(r.PreferredLanguages),
		DatePosted:         utc(r.DatePosted),
		FirstSeenAt:        r.FirstSeenAt.UTC(),
		UpdatedAt:          r.UpdatedAt.UTC(),
		LongOpen:           isLongOpen(r, now),
		Reposted:           r.RepostOf != nil,
		URL:                r.URL,
		ApplyURL:           r.ApplyURL,
		Saved:              r.Saved,
	}
}

func (r detailRow) detail(now time.Time) Detail {
	return Detail{
		Summary:      r.summary(now),
		Description:  r.Description,
		WorkHours:    r.WorkHours,
		Department:   r.Department,
		Language:     r.Language,
		Skills:       orEmpty(r.Skills),
		ValidThrough: utc(r.ValidThrough),
		Status:       r.Status,
		Company:      r.company(),
	}
}

// orEmpty is a list as JSON shows it: [] when empty, never null.
func orEmpty(list pg.Strings) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func (r detailRow) company() *Company {
	if r.EmployerID == nil {
		return nil
	}
	c := &Company{
		ID: *r.EmployerID, Name: r.EmployerName, Website: r.CompanyWebsite, LogoURL: r.EmployerLogo,
		Description: r.CompanyDescription, Industry: company.Shown(r.EmployerIndustry),
		Employees: r.CompanyEmployees, FoundedYear: r.CompanyFounded,
		Country: r.EmployerCountry, City: r.EmployerCity,
		Links: company.Links{}, Focus: []string(r.CompanyFocus),
		Hiring: Hiring{RemotePercent: r.CompanyRemotePercent},
	}
	if c.Focus == nil {
		c.Focus = []string{}
	}
	if r.CompanyLinks != nil && r.CompanyLinks.V != nil {
		c.Links = r.CompanyLinks.V
	}
	if r.CompanySize != nil {
		c.Size = &CompanySize{Band: *r.CompanySize, Estimated: r.CompanySizeSource == nil || *r.CompanySizeSource != company.SizeStated}
	}
	if r.CompanyOpenJobs != nil {
		c.Hiring.OpenJobs = *r.CompanyOpenJobs
	}
	if r.CompanyNewJobs != nil {
		c.Hiring.NewLast30Days = *r.CompanyNewJobs
	}
	if r.CompanyPayCurrency != nil && r.CompanyPayUnit != nil && (r.CompanyPayMin != nil || r.CompanyPayMax != nil) {
		c.Hiring.Pay = &TypicalPay{Currency: *r.CompanyPayCurrency, Unit: *r.CompanyPayUnit, Min: r.CompanyPayMin, Max: r.CompanyPayMax}
	}
	return c
}
