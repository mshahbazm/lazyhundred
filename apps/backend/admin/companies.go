package admin

import (
	"context"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/company"
	"app/cursor"
	"app/models"
	"app/pg"
	"app/posting"
)

// pageSize is how many rows an admin list page holds.
const pageSize = 50

// CompanyRow is a company in the list.
type CompanyRow struct {
	ID         uuid.UUID         `db:"id" json:"id"`
	Name       string            `db:"name" json:"name"`
	Website    *string           `db:"website" json:"website"`
	LogoURL    *string           `db:"logo_url" json:"logoUrl"`
	Industry   *company.Industry `db:"industry" json:"industry"`
	Kind       company.Kind      `db:"kind" json:"kind"`
	Size       *company.Size     `db:"size" json:"size"`
	Country    *string           `db:"country" json:"country"`
	OpenJobs   int32             `db:"open_jobs" json:"openJobs"`
	NewJobs30d int32             `db:"new_jobs_30d" json:"newJobs30d"`
	// ATS is read from its boards, not ats_sources (the enricher's copy, empty until it has run).
	ATS       pg.Strings `db:"ats" json:"ats"`
	CreatedAt time.Time  `db:"created_at" json:"createdAt"`
}

var companyRowColumns = `e.id, e.name, e.website, e.logo_url, e.industry, e.kind, e.size,
  ` + company.CountrySQL("e") + ` as country, e.open_jobs, e.new_jobs_30d,
  array(select distinct f.source from crawl.feeds f where f.employer_id = e.id order by 1) as ats, e.created_at`

// CompanyFilters are the companies list's filters, from the page's address.
type CompanyFilters struct {
	Q          string `json:"q"`
	HasWebsite *bool  `json:"hasWebsite"`
	Industry   string `json:"industry"`
	Country    string `json:"country"`
	ATS        string `json:"ats"`
	Size       string `json:"size"`
	// Sort is "open_jobs" (the default) or "newest".
	Sort   string `json:"sort"`
	Cursor string `json:"cursor"`
}

// Companies is a page of companies by open jobs (employers_open_jobs_idx, a
// count cursor) or newest first (employers_created_idx); filters are checked
// along that order.
func Companies(ctx context.Context, f CompanyFilters) (Page[CompanyRow], error) {
	var w pg.Where
	if f.Q != "" {
		w.Add("e.name ilike ? or e.website ilike ?", contains(f.Q), contains(f.Q))
	}
	if f.HasWebsite != nil {
		w.Add(map[bool]string{true: "e.website is not null", false: "e.website is null"}[*f.HasWebsite])
	}
	if f.Industry != "" {
		w.Add("e.industry = ?", f.Industry)
	}
	if f.Country != "" {
		w.Add(company.CountrySQL("e")+" = ?", strings.ToUpper(f.Country))
	}
	if f.ATS != "" {
		w.Add("exists (select 1 from crawl.feeds f where f.employer_id = e.id and f.source = ?)", f.ATS)
	}
	if f.Size != "" {
		w.Add("e.size = ?", f.Size)
	}

	if f.Sort == "newest" {
		after := cursor.DecodeOrFirst(&f.Cursor)
		if after != nil {
			w.Add("(e.created_at, e.id) < (?, ?)", after.At, after.ID)
		}
		rows, err := db.Select[CompanyRow](ctx, "select "+companyRowColumns+" from app.employers e where "+w.SQL()+
			" order by e.created_at desc, e.id desc limit ?", append(w.Args(), pageSize+1)...)
		if err != nil {
			return Page[CompanyRow]{}, err
		}
		rows, next := cursor.Trim(rows, pageSize, func(r CompanyRow) cursor.Key { return cursor.Key{At: r.CreatedAt, ID: r.ID} })
		return pageOf(f.Cursor, rows, next), nil
	}

	after := cursor.DecodeCountOrFirst(&f.Cursor)
	if after != nil {
		w.Add("(e.open_jobs, e.id) < (?, ?)", after.N, after.ID)
	}
	rows, err := db.Select[CompanyRow](ctx, "select "+companyRowColumns+" from app.employers e where "+w.SQL()+
		" order by e.open_jobs desc, e.id desc limit ?", append(w.Args(), pageSize+1)...)
	if err != nil {
		return Page[CompanyRow]{}, err
	}
	rows, next := cursor.TrimCount(rows, pageSize, func(r CompanyRow) cursor.CountKey {
		return cursor.CountKey{N: int64(r.OpenJobs), ID: r.ID}
	})
	return pageOf(f.Cursor, rows, next), nil
}

// Company is everything we hold about one company.
type Company struct {
	CompanyRow
	Description    *string             `json:"description"`
	Links          company.Links       `json:"links"`
	LogoSource     *company.LogoSource `json:"logoSource"`
	IndustryStated bool                `json:"industryStated"`
	SizeSource     *company.SizeSource `json:"sizeSource"`
	EmployeeCount  *int32              `json:"employeeCount"`
	FoundedYear    *int16              `json:"foundedYear"`
	Address        *company.Address    `json:"address"`
	HQ             struct {
		Country *string `json:"country"`
		City    *string `json:"city"`
	} `json:"hq"`
	HiresFrom        []string   `json:"hiresFrom"`
	RemotePercent    *int16     `json:"remotePercent"`
	DuplicatePercent *int16     `json:"duplicatePercent"`
	FocusCategories  []string   `json:"focusCategories"`
	TypicalPay       *Pay       `json:"typicalPay"`
	Enrich           Enrich     `json:"enrich"`
	UpdatedAt        time.Time  `json:"updatedAt"`
	Boards           []Board    `json:"boards"`
	Jobs             []JobRow   `json:"jobs"`
	Months           []MonthRow `json:"months"`
}

type Pay struct {
	Currency *string             `json:"currency"`
	Unit     *posting.SalaryUnit `json:"unit"`
	Min      *float64            `json:"min"`
	Max      *float64            `json:"max"`
}

type Enrich struct {
	FactsAt          *time.Time `json:"factsAt"`
	HomepageReadAt   *time.Time `json:"homepageReadAt"`
	HomepageError    *string    `json:"homepageError"`
	IndustryAt       *time.Time `json:"industryAt"`
	IndustryFailures int16      `json:"industryFailures"`
	IndustryError    *string    `json:"industryError"`
}

type Board struct {
	ID            uuid.UUID  `db:"id" json:"id"`
	Source        string     `db:"source" json:"source"`
	Slug          string     `db:"slug" json:"slug"`
	Name          *string    `db:"name" json:"name"`
	Status        string     `db:"status" json:"status"`
	FoundVia      string     `db:"found_via" json:"foundVia"`
	OpenJobs      int32      `db:"open_jobs" json:"openJobs"`
	Failures      int32      `db:"failures" json:"failures"`
	LastError     *string    `db:"last_error" json:"lastError"`
	LastCheckedAt *time.Time `db:"last_checked_at" json:"lastCheckedAt"`
	LastOkAt      *time.Time `db:"last_ok_at" json:"lastOkAt"`
	LastChangedAt *time.Time `db:"last_changed_at" json:"lastChangedAt"`
	NextCheckAt   time.Time  `db:"next_check_at" json:"nextCheckAt"`
	CatchingUp    bool       `db:"catching_up" json:"catchingUp"`
	CreatedAt     time.Time  `db:"created_at" json:"createdAt"`
}

type MonthRow struct {
	Month          string   `db:"month" json:"month"`
	Opened         int32    `db:"opened" json:"opened"`
	Backlog        int32    `db:"backlog" json:"backlog"`
	Closed         int32    `db:"closed" json:"closed"`
	OpenAtEnd      int32    `db:"open_at_end" json:"openAtEnd"`
	MedianDaysOpen *float64 `db:"median_days_open" json:"medianDaysOpen"`
}

// companyJobs is how many of a company's newest open jobs its page shows.
const companyJobs = 25

// FindCompany is one company in full: its boards, newest open jobs and months.
func FindCompany(ctx context.Context, id uuid.UUID) (Company, error) {
	row, err := db.SelectOne[CompanyRow](ctx, "select "+companyRowColumns+" from app.employers e where e.id = ?", id)
	if err != nil {
		return Company{}, err
	}
	e, err := db.SelectOne[models.Employer](ctx, "select * from app.employers where id = ?", id)
	if err != nil {
		return Company{}, err
	}
	city, err := db.SelectOne[*string](ctx, "select "+company.CitySQL("e")+" from app.employers e where e.id = ?", id)
	if err != nil {
		return Company{}, err
	}
	boards, err := db.Select[Board](ctx, `
		select id, source, slug, name, status, found_via, open_jobs, failures, last_error, last_checked_at,
		  last_ok_at, last_changed_at, next_check_at, catching_up, created_at
		from crawl.feeds where employer_id = ? order by open_jobs desc, source`, id)
	if err != nil {
		return Company{}, err
	}
	jobs, err := db.Select[JobRow](ctx, "select "+jobRowColumns+jobRowFrom+
		" where j.employer_id = ? and j.status = 'open' order by j.first_seen_at desc, j.id desc limit ?", id, companyJobs)
	if err != nil {
		return Company{}, err
	}
	jobs = withCompanies(jobs)
	months, err := db.Select[MonthRow](ctx, `
		select to_char(month, 'YYYY-MM-DD') as month, opened, backlog, closed, open_at_end, median_days_open::float8
		from app.employer_months where employer_id = ? order by month desc limit 24`, id)
	if err != nil {
		return Company{}, err
	}

	c := Company{
		CompanyRow: row, Description: e.Description, Links: e.Links.V, LogoSource: e.LogoSource,
		// The model's answer sets industry_key; an industry without one is what its ATS stated.
		IndustryStated: e.Industry != nil && e.IndustryKey == nil,
		SizeSource:     e.SizeSource, EmployeeCount: e.EmployeeCount, FoundedYear: e.FoundedYear,
		HiresFrom: e.HiresFrom, RemotePercent: e.RemotePercent, DuplicatePercent: e.DuplicatePercent,
		FocusCategories: e.FocusCategories, UpdatedAt: e.UpdatedAt, Boards: boards, Jobs: jobs, Months: months,
		Enrich: Enrich{
			FactsAt: e.FactsAt, HomepageReadAt: e.HomepageReadAt, HomepageError: e.HomepageError,
			IndustryAt: e.IndustryAt, IndustryFailures: e.IndustryFailures, IndustryError: e.IndustryError,
		},
	}
	if c.Links == nil {
		c.Links = company.Links{}
	}
	if e.Address != nil {
		c.Address = &e.Address.V
	}
	c.HQ.Country, c.HQ.City = e.HQCountry, city
	if e.PayCurrency != nil && e.PayUnit != nil {
		c.TypicalPay = &Pay{Currency: e.PayCurrency, Unit: e.PayUnit, Min: e.PayMin, Max: e.PayMax}
	}
	return c, nil
}

// contains is ilike text for the person's words, with % and _ meaning themselves.
func contains(q string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
}
