// Package datacompanyjobs is one company's jobs in the data API:
// GET /v1/data/companies/{id}/jobs (the job filters, the company from the path).
package datacompanyjobs

import (
	"go.laravel.com/web"

	"app/api"
	"app/dataapi"
	"app/datakeys"
)

// Index answers a page of the company's jobs in the order they changed.
func Index(r *web.Request) *web.Response {
	filters, err := dataapi.ReadJobFilters(r.URL.Query(), false)
	if err != nil {
		return web.Fail(err)
	}
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	jobs, next, err := dataapi.CompanyJobs(r, id, filters)
	if err != nil {
		return web.Fail(err)
	}
	datakeys.Returned(r, len(jobs))
	return api.Page(jobs, next)
}
