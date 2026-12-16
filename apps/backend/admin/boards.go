package admin

import (
	"context"
	"uuid"

	"go.laravel.com/db"

	"app/api"
	"app/crawl/job"
	"app/crawl/sources"
	"app/cursor"
	"app/pg"
)

// BoardListing deliberately omits internal errors, schedules and employer data.
type BoardListing struct {
	ID     uuid.UUID `db:"id" json:"-"`
	Source string    `db:"source" json:"source"`
	Slug   string    `db:"slug" json:"slug"`
	Status string    `db:"status" json:"status"`
	URL    string    `db:"-" json:"url"`
}

// Boards includes moved, dead and paused feeds so a directory comparison
// never treats them as new. Read by primary key without visiting any site.
func Boards(ctx context.Context, ats, after string) ([]BoardListing, *string, error) {
	const limit = 1000
	var w pg.Where
	if ats != "" {
		if _, err := sources.For(job.ATS(ats)); err != nil {
			return nil, nil, api.Invalid("ats", "Unknown ATS")
		}
		w.Add("source = ?", ats)
	}
	if after != "" {
		id, err := uuid.Parse(after)
		if err != nil {
			return nil, nil, cursor.Invalid()
		}
		w.Add("id > ?", id)
	}
	rows, err := db.Select[BoardListing](ctx,
		"select id, source, slug, status from crawl.feeds where "+w.SQL()+" order by id limit ?",
		append(w.Args(), limit+1)...)
	if err != nil {
		return nil, nil, err
	}
	var next *string
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1].ID.String()
		next = &last
	}
	for i, row := range rows {
		rows[i].URL = sources.BoardURL(job.ATS(row.Source), row.Slug)
	}
	return rows, next, nil
}
