package admin

import (
	"context"
	"slices"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/company"
	"app/cursor"
	"app/directory"
	"app/models"
	"app/pg"
	"app/posting"
)

// JobRow is a job in a list (the jobs page and a company's page).
type JobRow struct {
	ID            uuid.UUID              `db:"id" json:"id"`
	Title         string                 `db:"title" json:"title"`
	CompanyID     *uuid.UUID             `db:"company_id" json:"-"`
	CompanyName   *string                `db:"company_name" json:"-"`
	Company       *CompanyRef            `db:"-" json:"company"`
	Source        string                 `db:"source" json:"source"`
	Countries     pg.Strings             `db:"countries" json:"countries"`
	Category      *posting.Category      `db:"category" json:"category"`
	WorkplaceType *posting.WorkplaceType `db:"workplace_type" json:"workplaceType"`
	Status        posting.Status         `db:"status" json:"status"`
	FirstSeenAt   time.Time              `db:"first_seen_at" json:"firstSeenAt"`
	ClosedAt      *time.Time             `db:"closed_at" json:"closedAt"`
}

type CompanyRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// CompanyRefByID names a company for a filter that holds its id; nil when
// there is no such company.
func CompanyRefByID(ctx context.Context, id uuid.UUID) (*CompanyRef, error) {
	names, err := db.Select[string](ctx, "select "+company.NameSQL("e")+" from app.employers e where e.id = ?", id)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	return &CompanyRef{ID: id, Name: names[0]}, nil
}

const jobRowColumns = `j.id, j.title, j.employer_id as company_id, e.name as company_name, f.source,
  array(select distinct c from unnest(app.job_countries(j.locations)) c where c is not null) as countries,
  j.category, j.workplace_type, j.status, j.first_seen_at, j.closed_at`

const jobRowFrom = ` from app.jobs j join crawl.feeds f on f.id = j.feed_id left join app.employers e on e.id = j.employer_id`

// withCompanies fills each row's company from its joined columns.
func withCompanies(rows []JobRow) []JobRow {
	for i, r := range rows {
		if r.CompanyID != nil && r.CompanyName != nil {
			rows[i].Company = &CompanyRef{ID: *r.CompanyID, Name: *r.CompanyName}
		}
	}
	return rows
}

// JobFilters are the jobs list's filters, from the page's address: the job
// directory's own (Directory: words, places, pay, kind…, read as the Jobs
// page reads them), plus the state, the ATS and a company's jobs.
type JobFilters struct {
	Status    string            `json:"status"`
	ATS       string            `json:"ats"`
	Company   string            `json:"company"`
	Cursor    string            `json:"cursor"`
	Directory directory.Filters `json:"-"`
}

// Filters are the directory filters the list applies: the
// address's, with the ATS and the company folded in.
func (f JobFilters) Filters() directory.Filters {
	out := f.Directory
	out.HideDuplicates = false // one per set of copies is the seekers' view: staff see every row
	if slices.Contains(posting.ATSs, posting.ATS(f.ATS)) {
		out.Source = []posting.ATS{posting.ATS(f.ATS)}
	}
	if id, err := uuid.Parse(f.Company); err == nil {
		out.Employer = []uuid.UUID{id}
	}
	return out
}

// wordsProbe: a word search with at most this many matches is read from its
// index and sorted; more, and the list's own order finds them soon enough.
const wordsProbe = 2000

// Jobs is a page of every job we hold, open or closed, with no plan delay,
// through the job directory's own filters (directory.Conditions). Open jobs newest first (jobs_newest_idx), closed ones by when they closed
// (jobs_closed_idx). Filters are checked along that order, except a company's
// jobs (jobs_employer_idx) and a country among open jobs (jobs_country_codes_idx).
// With search words, the matching ids are fetched first (probeIDs) and
// sorted, unless there are many, when the order finds a page soon.
func Jobs(ctx context.Context, f JobFilters) (Page[JobRow], error) {
	after := cursor.DecodeOrFirst(&f.Cursor)
	open := f.Status != string(posting.Closed)
	at := "j.first_seen_at"
	if !open {
		at = "j.closed_at"
	}

	filters := f.Filters()
	conditions, err := directory.Conditions(ctx, filters, date.Now(ctx))
	if err != nil {
		return Page[JobRow]{}, err
	}
	var w pg.Where
	w.Add("j.status = ?", map[bool]string{true: "open", false: "closed"}[open])
	if filters.Title != "" && !open {
		// Closed jobs have no title index: the text index (title and text) narrows a title search first.
		w.Add("j.search @@ plainto_tsquery('simple', ?)", filters.Title)
	}
	for _, c := range conditions {
		w.Add(c.SQL, c.Args...)
	}
	if after != nil {
		w.Add("("+at+", j.id) < (?, ?)", after.At, after.ID)
	}

	if filters.Q != "" || filters.Title != "" {
		ids, err := probeIDs(ctx, w)
		if err != nil {
			return Page[JobRow]{}, err
		}
		if ids != nil && len(ids) == 0 {
			return pageOf[JobRow](f.Cursor, nil, nil), nil
		}
		if ids != nil {
			w.Add("j.id = any(?::uuid[])", ids)
		}
	}

	rows, err := db.Select[JobRow](ctx, "select "+jobRowColumns+jobRowFrom+" where "+w.SQL()+
		" order by "+at+" desc, j.id desc limit ?", append(w.Args(), pageSize+1)...)
	if err != nil {
		return Page[JobRow]{}, err
	}
	rows, next := cursor.Trim(rows, pageSize, func(r JobRow) cursor.Key {
		if !open && r.ClosedAt != nil {
			return cursor.Key{At: *r.ClosedAt, ID: r.ID}
		}
		return cursor.Key{At: r.FirstSeenAt, ID: r.ID}
	})
	return pageOf(f.Cursor, withCompanies(rows), next), nil
}

// probeIDs is the ids of the jobs these conditions (search words among them)
// pick, if there are at most wordsProbe; nil when there are more. Read by
// bitmap scans of the filters' own indexes only: Postgres guesses a word's
// count blindly and would otherwise walk the date index looking for a rare
// word (55 s over 1.5M open jobs; this way under a millisecond, ~0.3 s for a
// word in tens of thousands of jobs).
func probeIDs(ctx context.Context, w pg.Where) (pg.UUIDs, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (pg.UUIDs, error) {
		if _, err := db.Exec(ctx, "set local enable_indexscan = off"); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "set local enable_seqscan = off"); err != nil {
			return nil, err
		}
		ids, err := db.Select[uuid.UUID](ctx, "select j.id"+jobRowFrom+" where "+w.SQL()+" limit ?", append(w.Args(), wordsProbe+1)...)
		if err != nil || len(ids) > wordsProbe {
			return nil, err
		}
		return pg.UUIDs(append([]uuid.UUID{}, ids...)), nil
	})
}

// Job is every stored field of a job, internal bookkeeping included.
type Job struct {
	JobRow
	Identifier         string                   `json:"identifier"`
	URL                string                   `json:"url"`
	ApplyURL           *string                  `json:"applyUrl"`
	Description        string                   `json:"description"`
	Language           *string                  `json:"language"`
	DatePosted         *time.Time               `json:"datePosted"`
	ValidThrough       *time.Time               `json:"validThrough"`
	EmploymentType     []string                 `json:"employmentType"`
	Salary             *Pay                     `json:"salary"`
	Seniority          *posting.Seniority       `json:"seniority"`
	VisaSponsorship    *posting.VisaSponsorship `json:"visaSponsorship"`
	ExperienceYears    *int16                   `json:"experienceYears"`
	EducationLevel     *posting.EducationLevel  `json:"educationLevel"`
	ApplicantLocations []string                 `json:"applicantLocations"`
	Locations          []posting.Place          `json:"locations"`
	WorkHours          *string                  `json:"workHours"`
	Department         *string                  `json:"department"`
	Industry           *string                  `json:"industry"`
	HiringFor          *string                  `json:"hiringFor"`
	Skills             []string                 `json:"skills"`
	Board              struct {
		ID       uuid.UUID  `json:"id"`
		Source   string     `json:"source"`
		Slug     string     `json:"slug"`
		Status   string     `json:"status"`
		LastOkAt *time.Time `json:"lastOkAt"`
	} `json:"board"`
	Fingerprint  *string         `json:"fingerprint"`
	RepostOf     *uuid.UUID      `json:"repostOf"`
	PreExisting  *bool           `json:"preExisting"`
	LastSeenAt   time.Time       `json:"lastSeenAt"`
	MissedChecks int32           `json:"missedChecks"`
	ReopenedAt   *time.Time      `json:"reopenedAt"`
	ListingHash  *string         `json:"listingHash"`
	ContentHash  string          `json:"contentHash"`
	Stated       *posting.Stated `json:"stated"`
	CreatedAt    time.Time       `json:"createdAt"`
	UpdatedAt    time.Time       `json:"updatedAt"`
	// People's rows on it.
	Saves        int64 `json:"saves"`
	Applications int64 `json:"applications"`
	Prepared     int64 `json:"prepared"`
}

// FindJob is one job with everything we hold on it.
func FindJob(ctx context.Context, id uuid.UUID) (Job, error) {
	row, err := db.SelectOne[JobRow](ctx, "select "+jobRowColumns+jobRowFrom+" where j.id = ?", id)
	if err != nil {
		return Job{}, err
	}
	j, err := db.SelectOne[models.Job](ctx, "select * from app.jobs where id = ?", id)
	if err != nil {
		return Job{}, err
	}
	board, err := db.SelectOne[models.Feed](ctx, "select * from crawl.feeds where id = ?", j.FeedID)
	if err != nil {
		return Job{}, err
	}
	type people struct {
		Saves        int64 `db:"saves"`
		Applications int64 `db:"applications"`
		Prepared     int64 `db:"prepared"`
	}
	p, err := db.SelectOne[people](ctx, `
		select (select count(*) from app.saved_jobs where job_id = ?) as saves,
		  (select count(*) from app.applications where job_id = ?) as applications,
		  (select count(*) from app.prepared_applications where job_id = ?) as prepared`, id, id, id)
	if err != nil {
		return Job{}, err
	}

	out := Job{
		JobRow: withCompanies([]JobRow{row})[0], Identifier: j.Identifier, URL: j.URL, ApplyURL: j.ApplyURL,
		Description: j.Description, Language: j.Language, DatePosted: j.DatePosted, ValidThrough: j.ValidThrough,
		EmploymentType: j.EmploymentType, Seniority: j.Seniority, VisaSponsorship: j.VisaSponsorship,
		ExperienceYears: j.ExperienceYears, EducationLevel: j.EducationLevel, ApplicantLocations: j.ApplicantLocations,
		Locations: j.Locations.V, WorkHours: j.WorkHours, Department: j.Department, Industry: j.Industry,
		HiringFor: j.HiringFor, Skills: j.Skills, Fingerprint: j.Fingerprint, RepostOf: j.RepostOf,
		PreExisting: j.PreExisting, LastSeenAt: j.LastSeenAt, MissedChecks: j.MissedChecks, ReopenedAt: j.ReopenedAt,
		ListingHash: j.ListingHash, ContentHash: j.ContentHash, CreatedAt: j.CreatedAt, UpdatedAt: j.UpdatedAt,
		Saves: p.Saves, Applications: p.Applications, Prepared: p.Prepared,
	}
	if out.Locations == nil {
		out.Locations = []posting.Place{}
	}
	if j.SalaryMin != nil || j.SalaryMax != nil {
		out.Salary = &Pay{Currency: j.SalaryCurrency, Unit: j.SalaryUnit, Min: j.SalaryMin, Max: j.SalaryMax}
	}
	if j.Stated != nil {
		out.Stated = &j.Stated.V
	}
	out.Board.ID, out.Board.Source, out.Board.Slug = board.ID, string(board.Source), board.Slug
	out.Board.Status, out.Board.LastOkAt = string(board.Status), board.LastOkAt
	return out, nil
}
