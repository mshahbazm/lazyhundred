// Package newerjobs is GET /v1/jobs/newer: how many matching jobs a free
// plan doesn't show yet.
package newerjobs

import (
	"go.laravel.com/web"

	"app/api"
	"app/directory"
	"app/handlers/jobs"
)

// Index counts the jobs the plan's delay hides.
func Index(r *web.Request) *web.Response {
	filters, err := directory.ParseFilters(r.URL.Query())
	if err != nil {
		return web.Fail(err)
	}
	newer, err := directory.CountNewer(r, jobs.Reader(r), filters)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(newer)
}
