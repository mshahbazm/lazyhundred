package dataapi

import (
	"context"
	"net/url"
	"slices"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/company"
	"app/cursor"
	"app/pg"
	"app/posting"
)

// The values a job filter takes.
var (
	jobStatuses    = []string{"open", "closed", "all"}
	categories     = []posting.Category{posting.Sales, posting.Marketing, posting.Support, posting.Finance, posting.Admin, posting.Design, posting.Tech, posting.Engineering, posting.Other}
	seniorities    = []posting.Seniority{posting.InternLevel, posting.Entry, posting.Mid, posting.Senior, posting.Lead, posting.Executive}
	workplaceTypes = []posting.WorkplaceType{posting.Remote, posting.Hybrid, posting.Onsite}
	salaryUnits    = []posting.SalaryUnit{posting.Hour, posting.Day, posting.Week, posting.Month, posting.Year}
)

// longOpen: a job open longer than this is `longOpen` (evergreen: always
// hiring, or never filled).
const longOpen = 90 * 24 * time.Hour

// Job is a job posting (schema.org JobPosting names where one fits). Unknown
// is null (or an empty list), never a guess.
type Job struct {
	ID                 uuid.UUID                `json:"id"`
	Title              string                   `json:"title"`
	Description        string                   `json:"description"`
	URL                string                   `json:"url"`
	ApplyURL           *string                  `json:"applyUrl"`
	Language           *string                  `json:"language"`
	Status             posting.Status           `json:"status"`
	CompanyID          *uuid.UUID               `json:"companyId"`
	CompanyName        string                   `json:"companyName"`
	HiringFor          *string                  `json:"hiringFor"`
	ATS                string                   `json:"ats"`
	Places             []posting.Place          `json:"places"`
	Countries          []string                 `json:"countries"`
	ApplicantLocations []string                 `json:"applicantLocations"`
	Workplace          *posting.WorkplaceType   `json:"workplace"`
	Category           *posting.Category        `json:"category"`
	Seniority          *posting.Seniority       `json:"seniority"`
	EmploymentType     []string                 `json:"employmentType"`
	Department         *string                  `json:"department"`
	WorkHours          *string                  `json:"workHours"`
	VisaSponsorship    *posting.VisaSponsorship `json:"visaSponsorship"`
	ExperienceYears    *int16                   `json:"experienceYears"`
	EducationLevel     *posting.EducationLevel  `json:"educationLevel"`
	Pay                *Pay                     `json:"pay"`
	DatePosted         *time.Time               `json:"datePosted"`
	ValidThrough       *time.Time               `json:"validThrough"`
	FirstSeenAt        time.Time                `json:"firstSeenAt"`
	LastSeenAt         time.Time                `json:"lastSeenAt"`
	UpdatedAt          time.Time                `json:"updatedAt"`
	ClosedAt           *time.Time               `json:"closedAt"`
	ReopenedAt         *time.Time               `json:"reopenedAt"`
	ChangedAt          time.Time                `json:"changedAt"`
	PreExisting        *bool                    `json:"preExisting"`
	Reposted           bool                     `json:"reposted"`
	LongOpen           bool                     `json:"longOpen"`
}

// Pay is in one form: amounts in Currency (ISO 4217) per Unit, min ≤ max.
type Pay struct {
	Currency *string             `json:"currency"`
	Unit     *posting.SalaryUnit `json:"unit"`
	Min      *float64            `json:"min"`
	Max      *float64            `json:"max"`
}

// JobWithCompany is one job with its company (null while none is matched).
type JobWithCompany struct {
	Job
	Company *Company `json:"company"`
}

type jobRow struct {
	ID                 uuid.UUID                `db:"id"`
	Title              string                   `db:"title"`
	Description        string                   `db:"description"`
	URL                string                   `db:"url"`
	ApplyURL           *string                  `db:"apply_url"`
	Language           *string                  `db:"language"`
	Status             posting.Status           `db:"status"`
	EmployerID         *uuid.UUID               `db:"employer_id"`
	CompanyName        string                   `db:"company_name"`
	HiringFor          *string                  `db:"hiring_for"`
	ATS                string                   `db:"ats"`
	Locations          db.JSON[[]posting.Place] `db:"locations"`
	Countries          pg.Strings               `db:"countries"`
	ApplicantLocations pg.Strings               `db:"applicant_locations"`
	WorkplaceType      *posting.WorkplaceType   `db:"workplace_type"`
	Category           *posting.Category        `db:"category"`
	Seniority          *posting.Seniority       `db:"seniority"`
	EmploymentType     pg.Strings               `db:"employment_type"`
	Department         *string                  `db:"department"`
	WorkHours          *string                  `db:"work_hours"`
	VisaSponsorship    *posting.VisaSponsorship `db:"visa_sponsorship"`
	ExperienceYears    *int16                   `db:"experience_years"`
	EducationLevel     *posting.EducationLevel  `db:"education_level"`
	SalaryMin          *float64                 `db:"salary_min"`
	SalaryMax          *float64                 `db:"salary_max"`
	SalaryCurrency     *string                  `db:"salary_currency"`
	SalaryUnit         *posting.SalaryUnit      `db:"salary_unit"`
	DatePosted         *time.Time               `db:"date_posted"`
	ValidThrough       *time.Time               `db:"valid_through"`
	FirstSeenAt        time.Time                `db:"first_seen_at"`
	LastSeenAt         time.Time                `db:"last_seen_at"`
	UpdatedAt          time.Time                `db:"updated_at"`
	ClosedAt           *time.Time               `db:"closed_at"`
	ReopenedAt         *time.Time               `db:"reopened_at"`
	ChangedAt          time.Time                `db:"changed_at"`
	PreExisting        *bool                    `db:"pre_existing"`
	RepostOf           *uuid.UUID               `db:"repost_of"`
}

// jobChanged is when anything a buyer keeps about a job last changed: what the
// posting says, its closing, or its reopening. The same expression as
// jobs_changed_idx, so the order and cursor read the index.
const jobChanged = "greatest(j.updated_at, j.closed_at, j.reopened_at)"

// jobColumns selects a job (alias j, its feed f, its employer e).
var jobColumns = `j.id, j.title, j.description, j.url, j.apply_url, j.language, j.status, j.employer_id,
  coalesce(` + company.NameSQL("e") + `, f.name, ` + company.TidyBoardIDSQL("f.slug") + `) as company_name,
  j.hiring_for, f.source as ats, j.locations, coalesce(app.job_countries(j.locations), '{}') as countries,
  j.applicant_locations, j.workplace_type, j.category, j.seniority, j.employment_type, j.department, j.work_hours,
  j.visa_sponsorship, j.experience_years, j.education_level, j.salary_min::float8, j.salary_max::float8,
  j.salary_currency, j.salary_unit, j.date_posted, j.valid_through, j.first_seen_at,
  case when j.status = 'open' and j.missed_checks = 0 and f.last_ok_at > j.last_seen_at then f.last_ok_at
    else j.last_seen_at end as last_seen_at,
  j.updated_at, j.closed_at, j.reopened_at, ` + jobChanged + ` as changed_at, j.pre_existing, j.repost_of`

const jobsFrom = ` from app.jobs j join crawl.feeds f on f.id = j.feed_id left join app.employers e on e.id = j.employer_id`

func (r jobRow) job(now time.Time) Job {
	j := Job{
		ID: r.ID, Title: r.Title, Description: r.Description, URL: r.URL, ApplyURL: r.ApplyURL,
		Language: r.Language, Status: r.Status, CompanyID: r.EmployerID, CompanyName: r.CompanyName,
		HiringFor: r.HiringFor, ATS: r.ATS, Places: r.Locations.V, Countries: unique(r.Countries),
		ApplicantLocations: r.ApplicantLocations, Workplace: r.WorkplaceType, Category: r.Category,
		Seniority: r.Seniority, EmploymentType: r.EmploymentType, Department: r.Department,
		WorkHours: r.WorkHours, VisaSponsorship: r.VisaSponsorship, ExperienceYears: r.ExperienceYears,
		EducationLevel: r.EducationLevel, DatePosted: utcp(r.DatePosted), ValidThrough: utcp(r.ValidThrough),
		FirstSeenAt: r.FirstSeenAt.UTC(), LastSeenAt: r.LastSeenAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(), ClosedAt: utcp(r.ClosedAt),
		ReopenedAt: utcp(r.ReopenedAt), ChangedAt: r.ChangedAt.UTC(), PreExisting: r.PreExisting, Reposted: r.RepostOf != nil,
	}
	if j.Places == nil {
		j.Places = []posting.Place{}
	}
	if r.SalaryMin != nil || r.SalaryMax != nil {
		j.Pay = &Pay{Currency: r.SalaryCurrency, Unit: r.SalaryUnit, Min: r.SalaryMin, Max: r.SalaryMax}
	}
	// Open as far as we can show: from the earlier of its posting date and our
	// first sighting, to its closing or now.
	start := r.FirstSeenAt
	if r.DatePosted != nil && r.DatePosted.Before(start) {
		start = *r.DatePosted
	}
	end := now
	if r.ClosedAt != nil {
		end = *r.ClosedAt
	}
	j.LongOpen = end.Sub(start) > longOpen
	return j
}

// JobFilters are GET /jobs' filters (Employer: /jobs only; a company's own
// list gets its company from the path).
type JobFilters struct {
	Status         string
	Country        []string
	Category       []string
	Seniority      []string
	Workplace      []string
	MinPay         *float64
	PayCurrency    string
	PayUnit        string
	ATS            []string
	Employer       []uuid.UUID
	UpdatedSince   *time.Time
	FirstSeenSince *time.Time
	Cursor         string
	Limit          int
}

// ReadJobFilters reads the query string strictly; withEmployer for /jobs.
func ReadJobFilters(values url.Values, withEmployer bool) (JobFilters, error) {
	q := newReader(values)
	f := JobFilters{
		Status:         "all",
		Country:        q.countries("country"),
		Category:       oneOf(q, "category", categories),
		Seniority:      oneOf(q, "seniority", seniorities),
		Workplace:      oneOf(q, "workplace", workplaceTypes),
		MinPay:         q.number("minPay", 100_000_000),
		PayCurrency:    q.currency("payCurrency"),
		ATS:            oneOf(q, "ats", posting.ATSs),
		UpdatedSince:   q.since("updated_since"),
		FirstSeenSince: q.since("first_seen_since"),
		Cursor:         q.cursorText(),
		Limit:          q.limit(),
	}
	if s := q.text("status"); s != "" {
		if !slices.Contains(jobStatuses, s) {
			q.fail("status", "Use open, closed or all")
		}
		f.Status = s
	}
	if unit := q.text("payUnit"); unit != "" {
		if !slices.Contains(salaryUnits, posting.SalaryUnit(unit)) {
			q.fail("payUnit", "Use HOUR, DAY, WEEK, MONTH or YEAR")
		}
		f.PayUnit = unit
	}
	// Pay is compared as written, never converted: all three together.
	if (f.MinPay == nil) != (f.PayCurrency == "") || (f.MinPay == nil) != (f.PayUnit == "") {
		q.fail("minPay", "Send minPay, payCurrency and payUnit together")
	}
	if withEmployer {
		f.Employer = q.uuids("employer")
	} else if q.values.Has("employer") {
		q.fail("employer", "Unknown filter here: the company is in the path")
	}
	return f, q.err()
}

// Jobs is a page of jobs in the order they changed. Ids a buyer kept from
// before a company merge still find the company's jobs.
func Jobs(ctx context.Context, f JobFilters) ([]Job, *string, error) {
	var employers []uuid.UUID
	if f.Employer != nil {
		current, err := company.Resolve(ctx, f.Employer)
		if err != nil {
			return nil, nil, err
		}
		seen := map[uuid.UUID]bool{}
		for _, id := range current {
			if !seen[id] {
				seen[id] = true
				employers = append(employers, id)
			}
		}
	}
	return pageJobs(ctx, f, employers)
}

// CompanyJobs is a page of one company's jobs (merged-away ids resolved).
func CompanyJobs(ctx context.Context, companyID uuid.UUID, f JobFilters) ([]Job, *string, error) {
	c, err := FindCompany(ctx, companyID)
	if err != nil {
		return nil, nil, err
	}
	return pageJobs(ctx, f, []uuid.UUID{c.ID})
}

func pageJobs(ctx context.Context, f JobFilters, employers []uuid.UUID) ([]Job, *string, error) {
	after, err := cursor.Decode(f.Cursor)
	if err != nil {
		return nil, nil, err
	}
	now := date.Now(ctx)
	var w pg.Where
	w.Add(jobChanged+" <= ?", now.Add(-settle))
	// A literal, not a parameter: a generic plan can't prove a parameter
	// equals the partial indexes' status = 'open', and would skip them.
	switch f.Status {
	case "open":
		w.Add("j.status = 'open'")
	case "closed":
		w.Add("j.status = 'closed'")
	}
	if f.Country != nil {
		w.Add("app.job_countries(j.locations) && ?::text[]", pg.Strings(f.Country))
	}
	if f.Category != nil {
		w.Add("j.category = any(?::text[])", pg.Strings(f.Category))
	}
	if f.Seniority != nil {
		w.Add("j.seniority = any(?::text[])", pg.Strings(f.Seniority))
	}
	if f.Workplace != nil {
		w.Add("j.workplace_type = any(?::text[])", pg.Strings(f.Workplace))
	}
	if f.MinPay != nil {
		// The top of the range (or the only figure) reaches it, in that currency and unit, as written.
		w.Add("j.salary_currency = ? and j.salary_unit = ? and coalesce(j.salary_max, j.salary_min) >= ?", f.PayCurrency, f.PayUnit, *f.MinPay)
	}
	if f.ATS != nil {
		w.Add("f.source = any(?::text[])", pg.Strings(f.ATS))
	}
	if employers != nil {
		w.Add("j.employer_id = any(?::uuid[])", pg.UUIDs(employers))
	}
	if f.UpdatedSince != nil {
		w.Add(jobChanged+" >= ?", *f.UpdatedSince)
	}
	if f.FirstSeenSince != nil {
		w.Add("j.first_seen_at >= ?", *f.FirstSeenSince)
	}
	if after != nil {
		w.Add("("+jobChanged+", j.id) > (?, ?)", after.At, after.ID)
	}
	rows, err := db.Select[jobRow](ctx, "select "+jobColumns+jobsFrom+" where "+w.SQL()+
		" order by "+jobChanged+", j.id limit ?", append(w.Args(), f.Limit+1)...)
	if err != nil {
		return nil, nil, err
	}
	rows, next := cursor.Trim(rows, f.Limit, func(r jobRow) cursor.Key { return cursor.Key{At: r.ChangedAt, ID: r.ID} })
	out := make([]Job, len(rows))
	for i, r := range rows {
		out[i] = r.job(now)
	}
	return out, next, nil
}

// FindJob is one job, open or closed, with its company.
func FindJob(ctx context.Context, id uuid.UUID) (JobWithCompany, error) {
	type row struct {
		jobRow
		companyRow
	}
	r, err := db.SelectOne[row](ctx, "select "+jobColumns+", "+companyColumns("e")+jobsFrom+" where j.id = ?", id)
	if err != nil {
		return JobWithCompany{}, err
	}
	return JobWithCompany{Job: r.jobRow.job(date.Now(ctx)), Company: r.companyRow.company()}, nil
}

// utcp is a time in UTC (the guide promises UTC, whatever the server's zone).
func utcp(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func unique(values []string) []string {
	out := []string{}
	for _, v := range values {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
