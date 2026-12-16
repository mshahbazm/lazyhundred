// Package datacompanies is the data API's companies: GET /v1/data/companies
// and /companies/{id}.
package datacompanies

import (
	"go.laravel.com/web"

	"app/api"
	"app/dataapi"
	"app/datakeys"
)

// Index answers a page of companies in the order they changed.
func Index(r *web.Request) *web.Response {
	filters, err := dataapi.ReadCompanyFilters(r.URL.Query())
	if err != nil {
		return web.Fail(err)
	}
	companies, next, err := dataapi.Companies(r, filters)
	if err != nil {
		return web.Fail(err)
	}
	datakeys.Returned(r, len(companies))
	return api.Page(companies, next)
}

// Show answers one company (a merged-away id answers with the company it became).
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	c, err := dataapi.FindCompany(r, id)
	if err != nil {
		return web.Fail(err)
	}
	datakeys.Returned(r, 1)
	return api.OK(c)
}
