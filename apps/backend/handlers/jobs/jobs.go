// Package jobs is the job directory for the extension and other clients:
// GET /v1/jobs (filters, order, cursor pages) and GET /v1/jobs/{id}.
// Signed-in only: there is no public JSON job endpoint (the public job board
// is the dashboard's pages, handlers/jobpages).
package jobs

import (
	"net/http"
	"time"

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
	reader := Reader(r)
	page, err := directory.List(r, reader, q)
	if err != nil {
		return web.Fail(err)
	}
	CountSearch(r, q, reader.Now)
	var matches *int
	if agents.Is(r) && q.Sort == directory.ForYou {
		matches = &page.ProfileMatches
	}
	return api.JobPage(page.Items, page.Next, matches, page.EarlyAccess)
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
	job, err := directory.Find(r, Reader(r), id)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(job)
}

// Reader is the person signed in, reading now (/v1, and the job board for a
// signed-in person; the board picks directory.GuestReader itself for a
// guest). With nobody signed in it panics: a route that lost its sign-in
// fails rather than serve a guest's view.
func Reader(r *web.Request) directory.Reader {
	return directory.ReaderOf(models.CurrentUser(r), date.Now(r))
}
