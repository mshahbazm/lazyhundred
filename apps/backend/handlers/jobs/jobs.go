// Package jobs is the job directory for the extension and other clients:
// GET /v1/jobs (filters, order, cursor pages) and GET /v1/jobs/{id}.
// A guest (no token) reads the same capped view as the public job board
// (directory.BoardList: the first GuestMax jobs of a search, no posting links),
// so the extension can show jobs before sign-in.
package jobs

import (
	"net/http"
	"slices"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/directory"
	"app/models"
)

// Index lists open jobs for the reader.
func Index(r *web.Request) *web.Response {
	q, err := directory.ParseQuery(agents.PageQuery(r))
	if err != nil {
		return web.Fail(err)
	}
	reader := Viewer(r)
	if reader.Guest {
		page, err := directory.BoardList(r, reader, q)
		if err != nil {
			return web.Fail(err)
		}
		CountSearch(r, q, reader.Now)
		items := slices.Clone(page.Items)
		for i := range items {
			items[i] = WithoutPosting(items[i])
		}
		return api.JobPage(items, page.Next, nil, false, page.EarlyAccess)
	}
	page, err := directory.List(r, reader, q)
	if err != nil {
		return web.Fail(err)
	}
	CountSearch(r, q, reader.Now)
	if page.EarlyAccess != nil {
		page.EarlyAccess.ProURL = config.From(r).App.URL + "/app/pro"
	}
	var matches *int
	if q.Sort == directory.ForYou {
		matches = &page.ProfileMatches
	}
	return api.JobPage(page.Items, page.Next, matches, page.MoreMatches, page.EarlyAccess)
}

// CountSearch skips speculative loads on both the public board and the API.
func CountSearch(r *web.Request, q directory.Query, now time.Time) {
	if r.Method == http.MethodGet && !r.IsPrefetch() && r.Err() == nil {
		directory.CountSearch(q, now)
	}
}

// Show is one job with its company.
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	reader := Viewer(r)
	job, err := directory.Find(r, reader, id)
	if err != nil {
		return web.Fail(err)
	}
	if reader.Guest {
		job.Summary = WithoutPosting(job.Summary)
	}
	return api.OK(job)
}

// Viewer is who reads the directory: the person signed in, else a guest.
func Viewer(r *web.Request) directory.Reader {
	if models.CurrentUser(r) == nil {
		return directory.GuestReader(date.Now(r))
	}
	return Reader(r)
}

// WithoutPosting is a job without its posting's links: a guest applies by signing in.
func WithoutPosting(s directory.Summary) directory.Summary {
	s.URL, s.ApplyURL = "", nil
	return s
}

// Reader is the person signed in, reading now (/v1, and the job board for a
// signed-in person; the board picks directory.GuestReader itself for a
// guest). With nobody signed in it panics: a route that lost its sign-in
// fails rather than serve a guest's view.
func Reader(r *web.Request) directory.Reader {
	return directory.ReaderOf(models.CurrentUser(r), date.Now(r))
}
