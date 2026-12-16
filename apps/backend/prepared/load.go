package prepared

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/apply"
	"app/directory"
	"app/forms"
	"app/models"
	"app/profile"
)

// job is a directory job as the queue needs it.
type job struct {
	ID         uuid.UUID  `db:"id"`
	Title      string     `db:"title"`
	Status     string     `db:"status"`
	URL        string     `db:"url"`
	ApplyURL   *string    `db:"apply_url"`
	Identifier string     `db:"identifier"`
	EmployerID *uuid.UUID `db:"employer_id"`
	Company    *string    `db:"company"`
	Source     string     `db:"source"`
	Slug       string     `db:"slug"`
}

func (j job) form() forms.Job {
	return forms.Job{Source: j.Source, Slug: j.Slug, Identifier: j.Identifier, URL: j.URL, ApplyURL: j.ApplyURL}
}

// pageURLs are the job's addresses: its page, its apply link and the page the extension opens.
func (j job) pageURLs() map[string]bool {
	urls := map[string]bool{j.URL: true, forms.ApplyPageURL(j.form()): true}
	if j.ApplyURL != nil && *j.ApplyURL != "" {
		urls[*j.ApplyURL] = true
	}
	return urls
}

// employerName is what we call an employer (the jobs list's rule): a name
// that is one of its boards' ids is never shown as is, but the board's own
// name, else its website's, else the id made readable.
const employerName = `coalesce((
		select coalesce(nullif(b.name, b.slug), initcap(split_part(e.website, '.', 1)),
			initcap(regexp_replace(split_part(regexp_replace(b.slug, '^[a-z0-9]+:', '', 'i'), '/', 1), '[-_]+', ' ', 'g')))
		from crawl.feeds b where b.employer_id = e.id and b.slug = e.name limit 1
	),
	case when e.name ~* '[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}'
		then coalesce(initcap(split_part(e.website, '.', 1)),
			initcap(regexp_replace(split_part(regexp_replace(e.name, '^[a-z0-9]+:', '', 'i'), '/', 1), '[-_]+', ' ', 'g'))) end,
	e.name)`

func loadJobs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]job, error) {
	out := map[uuid.UUID]job{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := db.Select[job](ctx, `
		select j.id, j.title, j.status, j.url, j.apply_url, j.identifier, j.employer_id,
			coalesce(j.hiring_for, `+employerName+`, f.name) as company, f.source, f.slug
		from app.jobs j
		join crawl.feeds f on f.id = j.feed_id
		left join app.employers e on e.id = j.employer_id
		where j.id in (?) and `+directory.AccessibleJobSQL, db.In(ids), directory.AccessLimit(ctx))
	for _, r := range rows {
		out[r.ID] = r
	}
	return out, err
}

func loadJob(ctx context.Context, id uuid.UUID) (job, error) {
	jobs, err := loadJobs(ctx, []uuid.UUID{id})
	if err != nil {
		return job{}, err
	}
	j, ok := jobs[id]
	if !ok {
		return job{}, apiNotFound("No such job")
	}
	return j, nil
}

func loadResumes(ctx context.Context, userID uuid.UUID) ([]resume, error) {
	return db.Select[resume](ctx, `
		select id, label, file_name, is_default from app.resumes
		where user_id = ? order by is_default desc, created_at desc`, userID)
}

// facts is what prefill reads: the profile, the answer bank and the CVs.
type facts struct {
	profile *profile.Profile
	bank    []apply.BankEntry
	resumes []resume
}

func (f facts) forJob(urls map[string]bool) apply.Facts {
	return apply.Facts{Profile: f.profile, Bank: f.bank, JobURLs: urls, HasResume: len(f.resumes) > 0}
}

func loadFacts(ctx context.Context, userID uuid.UUID) (facts, error) {
	var f facts
	var err error
	if f.profile, err = profile.ForFilling(ctx, userID); err != nil {
		return f, err
	}
	if f.bank, err = db.Select[apply.BankEntry](ctx, `
		select id::text, question_norm, answer, for_job_url from app.answers where user_id = ?`, userID); err != nil {
		return f, err
	}
	f.resumes, err = loadResumes(ctx, userID)
	return f, err
}

// findRow is the person's row by id or by job; nil when there is none.
func findRow(ctx context.Context, userID uuid.UUID, by string, key uuid.UUID) (*models.PreparedApplication, error) {
	return selectRow(ctx, `select * from app.prepared_applications where user_id = ? and `+by+` = ?`, userID, key)
}

// lockRow is findRow, locked until the transaction ends: read the answers,
// merge, write them back, without another request's write landing in between.
func lockRow(ctx context.Context, userID uuid.UUID, by string, key uuid.UUID) (*models.PreparedApplication, error) {
	return selectRow(ctx, `select * from app.prepared_applications where user_id = ? and `+by+` = ? for update`, userID, key)
}

// ownRow is a signed-in read, including the current plan. Workers use findRow.
func ownRow(ctx context.Context, userID, id uuid.UUID) (models.PreparedApplication, error) {
	row, err := selectRow(ctx, `select * from app.prepared_applications where user_id = ? and id = ? and `+directory.AccessibleRecordSQL, userID, id, directory.AccessLimit(ctx))
	if err != nil {
		return models.PreparedApplication{}, err
	}
	if row == nil {
		return models.PreparedApplication{}, notInQueue()
	}
	return *row, nil
}

func selectRow(ctx context.Context, query string, args ...any) (*models.PreparedApplication, error) {
	rows, err := db.Select[models.PreparedApplication](ctx, query, args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// releaseStale puts applications left applying too long (tab closed,
// browser gone) back to ready. One statement.
func releaseStale(ctx context.Context, userID uuid.UUID, now time.Time) error {
	_, err := db.Exec(ctx, `
		update app.prepared_applications set status = 'ready', started_at = null, updated_at = now()
		where user_id = ? and status = 'applying' and started_at < ?`, userID, now.Add(-StaleApplying))
	return err
}
