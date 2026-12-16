package discover

// Boards linked from the jobs we already store: a job's page or apply link on
// another ATS (agencies, job boards that repost), or a board URL written in
// its text ("see all our jobs at jobs.lever.co/acme"). Reads app.jobs in
// batches by id, so memory stays flat however many jobs there are.
// `job_text [--batch N]`. Safe to rerun; no network. The scheduler keeps the
// last id read and reads only jobs added since.

import (
	"context"
	"strings"

	"go.laravel.com/db"

	"app/crawl/job"
	"app/crawl/shapes"
)

var jobTextWay = Way{
	Name:  ViaJobText,
	About: "board URLs in stored jobs (page, apply link, text) [--batch N, default 2000]",
	Run: func(ctx context.Context, r *Run) error {
		batch, err := IntFlag(r, "batch", 2000)
		if err != nil {
			return err
		}
		_, err = ReadJobText(ctx, r, "", max(1, batch), nil)
		return err
	},
}

type jobTextRow struct {
	ID          string  `db:"id"`
	URL         string  `db:"url"`
	ApplyURL    *string `db:"apply_url"`
	Description string  `db:"description"`
	Source      string  `db:"source"`
	Slug        string  `db:"slug"`
}

// Ids are taken when a row is made, not when its transaction commits: stopping 5 minutes
// short of now means a job committed late still lands after the cursor, not behind it.
const jobTextQuery = `
	select j.id::text as id, j.url, j.apply_url, j.description, f.source, f.slug
	from app.jobs j join crawl.feeds f on f.id = j.feed_id
	where %s j.id < uuidv7(interval '-5 minutes')
	order by j.id limit ?`

// ReadJobText reads the jobs after `after` (a job id; ids are UUID v7, so
// later = added later; "" = from the first) up to 5 minutes ago, or until
// the run is stopped. onBatch hears the last id read after each batch is
// saved. Returns the last id read.
func ReadJobText(ctx context.Context, r *Run, after string, batch int, onBatch func(after string) error) (string, error) {
	read := 0
	for !r.Stopped() {
		var rows []jobTextRow
		var err error
		if after != "" {
			rows, err = db.Select[jobTextRow](ctx, strings.Replace(jobTextQuery, "%s", "j.id > ?::uuid and", 1), after, batch)
		} else {
			rows, err = db.Select[jobTextRow](ctx, strings.Replace(jobTextQuery, "%s", "", 1), batch)
		}
		if err != nil {
			return after, err
		}
		if len(rows) == 0 {
			break
		}
		after = rows[len(rows)-1].ID
		read += len(rows)
		var found []shapes.Found
		for _, row := range rows {
			own := strings.ToLower(shapes.Found{Source: job.ATS(row.Source), Company: row.Slug}.Key())
			var inJob []shapes.Found
			for _, u := range []string{row.URL, deref(row.ApplyURL)} {
				if u == "" {
					continue
				}
				if f, ok := shapes.CompanyFromURL(u); ok {
					inJob = append(inJob, f)
				}
			}
			for _, f := range append(inJob, shapes.CompaniesInText(row.Description)...) {
				// A job linking its own board tells us nothing new.
				if strings.ToLower(f.Key()) != own {
					found = append(found, f)
				}
			}
		}
		if _, err := r.Save(ctx, found); err != nil {
			return after, err
		}
		if onBatch != nil {
			if err := onBatch(after); err != nil {
				return after, err
			}
		}
		if read%(batch*25) < batch {
			r.Logf("  %d jobs read, %d boards so far", read, r.Total())
		}
	}
	r.Logf("  %d jobs read", read)
	return after, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
