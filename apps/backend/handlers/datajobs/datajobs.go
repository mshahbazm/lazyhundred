// Package datajobs is the data API's jobs: GET /v1/data/jobs and /jobs/{id}.
package datajobs

import (
	"go.laravel.com/web"

	"app/api"
	"app/dataapi"
	"app/datakeys"
)

// Index answers a page of jobs in the order they changed.
func Index(r *web.Request) *web.Response {
	filters, err := dataapi.ReadJobFilters(r.URL.Query(), true)
	if err != nil {
		return web.Fail(err)
	}
	jobs, next, err := dataapi.Jobs(r, filters)
	if err != nil {
		return web.Fail(err)
	}
	datakeys.Returned(r, len(jobs))
	return api.Page(jobs, next)
}

// Show answers one job, open or closed, with its company.
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	job, err := dataapi.FindJob(r, id)
	if err != nil {
		return web.Fail(err)
	}
	datakeys.Returned(r, 1)
	return api.OK(job)
}
