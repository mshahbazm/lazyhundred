// Package dataapi is the data API's read side (/v1/data): jobs and companies
// for buyers, read-only, nothing personal (docs/data-api.md is the buyer's
// guide: keep it in step). Every list pages forward by (changedAt, id),
// oldest first, so a buyer pulls everything once and then only what changed
// since: jobs_changed_idx and employers_changed_idx hold that order. Rows are
// mapped to Job / Company / Month: never feed ids, hashes, `stated`, sources
// or enrich bookkeeping.
package dataapi

import (
	"context"
	"net/url"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/company"
	"app/cursor"
	"app/pg"
	"app/posting"
)

// settle: lists leave out rows changed in the last few minutes. A change is
// stamped with its transaction's start (now()), so a crawl save still running
// could commit a row behind a cursor a buyer already holds; by this age every
// such transaction has finished.
const settle = 5 * time.Minute

// Company is a company that hires (or recruits) through the boards we watch.
type Company struct {
	ID               uuid.UUID         `json:"id"`
	Name             string            `json:"name"`
	Website          *string           `json:"website"`
	LinkedIn         *string           `json:"linkedin"`
	Links            company.Links     `json:"links"`
	LogoURL          *string           `json:"logoUrl"`
	Description      *string           `json:"description"`
	Industry         *company.Industry `json:"industry"`
	Kind             company.Kind      `json:"kind"`
	Size             *Size             `json:"size"`
	EmployeeCount    *int32            `json:"employeeCount"`
	FoundedYear      *int16            `json:"foundedYear"`
	HQ               Place             `json:"hq"`
	OpenJobs         int32             `json:"openJobs"`
	NewJobs30d       int32             `json:"newJobs30d"`
	RemotePercent    *int16            `json:"remotePercent"`
	DuplicatePercent *int16            `json:"duplicatePercent"`
	FocusCategories  []string          `json:"focusCategories"`
	TypicalPay       *TypicalPay       `json:"typicalPay"`
	ATS              []string          `json:"ats"`
	FirstSeenAt      time.Time         `json:"firstSeenAt"`
	ChangedAt        time.Time         `json:"changedAt"`
}

type Size struct {
	Band   company.Size `json:"band"`
	Stated bool         `json:"stated"`
}

type Place struct {
	Country *string `json:"country"`
	City    *string `json:"city"`
}

type TypicalPay struct {
	Currency string             `json:"currency"`
	Unit     posting.SalaryUnit `json:"unit"`
	Min      *float64           `json:"min"`
	Max      *float64           `json:"max"`
}

// companyRow is the columns companyColumns selects (as c_*, so a job's row
// can carry its company's too).
type companyRow struct {
	ID               *uuid.UUID              `db:"c_id"`
	Name             *string                 `db:"c_name"`
	Website          *string                 `db:"c_website"`
	Links            *db.JSON[company.Links] `db:"c_links"`
	LogoURL          *string                 `db:"c_logo_url"`
	Description      *string                 `db:"c_description"`
	Industry         *company.Industry       `db:"c_industry"`
	Kind             *company.Kind           `db:"c_kind"`
	Size             *company.Size           `db:"c_size"`
	SizeSource       *company.SizeSource     `db:"c_size_source"`
	EmployeeCount    *int32                  `db:"c_employee_count"`
	FoundedYear      *int16                  `db:"c_founded_year"`
	Country          *string                 `db:"c_country"`
	City             *string                 `db:"c_city"`
	OpenJobs         *int32                  `db:"c_open_jobs"`
	NewJobs30d       *int32                  `db:"c_new_jobs_30d"`
	RemotePercent    *int16                  `db:"c_remote_percent"`
	DuplicatePercent *int16                  `db:"c_duplicate_percent"`
	FocusCategories  pg.Strings              `db:"c_focus_categories"`
	PayMin           *float64                `db:"c_pay_min"`
	PayMax           *float64                `db:"c_pay_max"`
	PayCurrency      *string                 `db:"c_pay_currency"`
	PayUnit          *posting.SalaryUnit     `db:"c_pay_unit"`
	ATSSources       pg.Strings              `db:"c_ats_sources"`
	CreatedAt        *time.Time              `db:"c_created_at"`
	ChangedAt        *time.Time              `db:"c_changed_at"`
}

// companyColumns selects a company over alias e.
func companyColumns(e string) string {
	return `e.id as c_id, ` + company.NameSQL(e) + ` as c_name, e.website as c_website, e.links as c_links,
	  e.logo_url as c_logo_url, e.description as c_description, e.industry as c_industry, e.kind as c_kind,
	  e.size as c_size, e.size_source as c_size_source, e.employee_count as c_employee_count,
	  e.founded_year as c_founded_year, ` + company.CountrySQL(e) + ` as c_country, ` + company.CitySQL(e) + ` as c_city,
	  e.open_jobs as c_open_jobs, e.new_jobs_30d as c_new_jobs_30d, e.remote_percent as c_remote_percent,
	  e.duplicate_percent as c_duplicate_percent, coalesce(e.focus_categories, '{}') as c_focus_categories,
	  e.pay_min::float8 as c_pay_min, e.pay_max::float8 as c_pay_max, e.pay_currency as c_pay_currency, e.pay_unit as c_pay_unit,
	  coalesce(e.ats_sources, '{}') as c_ats_sources, e.created_at as c_created_at, ` + company.ChangedAtSQL(e) + ` as c_changed_at`
}

func (r companyRow) company() *Company {
	if r.ID == nil {
		return nil
	}
	links := company.Links{}
	if r.Links != nil && r.Links.V != nil {
		links = r.Links.V
	}
	c := &Company{
		ID: *r.ID, Name: deref(r.Name), Website: r.Website, Links: links, LogoURL: r.LogoURL,
		Description: r.Description, Industry: company.Shown(r.Industry), Kind: company.Unknown,
		EmployeeCount: r.EmployeeCount, FoundedYear: r.FoundedYear, HQ: Place{Country: r.Country, City: r.City},
		OpenJobs: deref(r.OpenJobs), NewJobs30d: deref(r.NewJobs30d), RemotePercent: r.RemotePercent,
		DuplicatePercent: r.DuplicatePercent, FocusCategories: r.FocusCategories, ATS: r.ATSSources,
		FirstSeenAt: deref(r.CreatedAt).UTC(), ChangedAt: deref(r.ChangedAt).UTC(),
	}
	if l, ok := links["linkedin"]; ok {
		c.LinkedIn = &l
	}
	if r.Kind != nil {
		c.Kind = *r.Kind
	}
	if r.Size != nil {
		c.Size = &Size{Band: *r.Size, Stated: r.SizeSource != nil && *r.SizeSource == company.SizeStated}
	}
	if r.PayCurrency != nil && r.PayUnit != nil && (r.PayMin != nil || r.PayMax != nil) {
		c.TypicalPay = &TypicalPay{Currency: *r.PayCurrency, Unit: *r.PayUnit, Min: r.PayMin, Max: r.PayMax}
	}
	return c
}

// CompanyFilters are GET /companies' filters.
type CompanyFilters struct {
	Country      []string
	Industry     []string
	Size         []string
	HasOpenJobs  *bool
	ATS          []string
	UpdatedSince *time.Time
	Cursor       string
	Limit        int
}

// ReadCompanyFilters reads the query string strictly.
func ReadCompanyFilters(values url.Values) (CompanyFilters, error) {
	q := newReader(values)
	f := CompanyFilters{
		Country:      q.countries("country"),
		Industry:     oneOf(q, "industry", company.Industries),
		Size:         oneOf(q, "size", company.Sizes),
		HasOpenJobs:  q.boolean("hasOpenJobs"),
		ATS:          oneOf(q, "ats", posting.ATSs),
		UpdatedSince: q.since("updated_since"),
		Cursor:       q.cursorText(),
		Limit:        q.limit(),
	}
	return f, q.err()
}

// Companies is a page of companies in the order they changed.
func Companies(ctx context.Context, f CompanyFilters) ([]Company, *string, error) {
	after, err := cursor.Decode(f.Cursor)
	if err != nil {
		return nil, nil, err
	}
	changed := company.ChangedAtSQL("e")
	var w pg.Where
	w.Add(changed+" <= ?", date.Now(ctx).Add(-settle))
	if f.Country != nil {
		w.Add(company.CountrySQL("e")+" = any(?::text[])", pg.Strings(f.Country))
	}
	if f.Industry != nil {
		w.Add("e.industry = any(?::text[])", pg.Strings(f.Industry))
	}
	if f.Size != nil {
		w.Add("e.size = any(?::text[])", pg.Strings(f.Size))
	}
	if f.HasOpenJobs != nil {
		w.Add(map[bool]string{true: "e.open_jobs > 0", false: "e.open_jobs = 0"}[*f.HasOpenJobs])
	}
	if f.ATS != nil {
		w.Add("e.ats_sources && ?::text[]", pg.Strings(f.ATS))
	}
	if f.UpdatedSince != nil {
		w.Add(changed+" >= ?", *f.UpdatedSince)
	}
	if after != nil {
		w.Add("("+changed+", e.id) > (?, ?)", after.At, after.ID)
	}
	rows, err := db.Select[companyRow](ctx, "select "+companyColumns("e")+" from app.employers e where "+w.SQL()+
		" order by "+changed+", e.id limit ?", append(w.Args(), f.Limit+1)...)
	if err != nil {
		return nil, nil, err
	}
	rows, next := cursor.Trim(rows, f.Limit, func(r companyRow) cursor.Key { return cursor.Key{At: *r.ChangedAt, ID: *r.ID} })
	out := make([]Company, len(rows))
	for i, r := range rows {
		out[i] = *r.company()
	}
	return out, next, nil
}

// FindCompany is the company an id stands for now (a merged-away id finds the
// company it was merged into, under its current id); NotFound when none.
func FindCompany(ctx context.Context, id uuid.UUID) (Company, error) {
	current, err := company.ResolveOne(ctx, id)
	if err != nil {
		return Company{}, err
	}
	row, err := db.SelectOne[companyRow](ctx, "select "+companyColumns("e")+" from app.employers e where e.id = ?", current)
	if err != nil {
		return Company{}, err
	}
	return *row.company(), nil
}

// Month is one company's finished UTC month. Kept for good.
type Month struct {
	Month          string                 `json:"month"`
	Opened         int32                  `json:"opened"`
	Backlog        int32                  `json:"backlog"`
	Closed         int32                  `json:"closed"`
	OpenAtEnd      int32                  `json:"openAtEnd"`
	MedianDaysOpen *float64               `json:"medianDaysOpen"`
	DaysOpenJobs   int32                  `json:"daysOpenJobs"`
	OpenedBy       company.MonthBreakdown `json:"openedBy"`
	OpenBy         company.MonthBreakdown `json:"openBy"`
}

// Months is a company's finished months, oldest first: a few rows a year, so
// one list, not pages.
func Months(ctx context.Context, id uuid.UUID) ([]Month, error) {
	c, err := FindCompany(ctx, id)
	if err != nil {
		return nil, err
	}
	type row struct {
		Month          string                          `db:"month"`
		Opened         int32                           `db:"opened"`
		Backlog        int32                           `db:"backlog"`
		Closed         int32                           `db:"closed"`
		OpenAtEnd      int32                           `db:"open_at_end"`
		MedianDaysOpen *float64                        `db:"median_days_open"`
		DaysOpenJobs   int32                           `db:"days_open_jobs"`
		OpenedBy       db.JSON[company.MonthBreakdown] `db:"opened_by"`
		OpenBy         db.JSON[company.MonthBreakdown] `db:"open_by"`
	}
	rows, err := db.Select[row](ctx, `
		select to_char(month, 'YYYY-MM') as month, opened, backlog, closed, open_at_end, median_days_open::float8,
		  days_open_jobs, opened_by, open_by
		from app.employer_months where employer_id = ? order by month`, c.ID)
	if err != nil {
		return nil, err
	}
	out := make([]Month, len(rows))
	for i, r := range rows {
		out[i] = Month{r.Month, r.Opened, r.Backlog, r.Closed, r.OpenAtEnd, r.MedianDaysOpen, r.DaysOpenJobs, r.OpenedBy.V, r.OpenBy.V}
	}
	return out, nil
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}
