// Package datacompanymonths is one company's finished months in the data API:
// GET /v1/data/companies/{id}/months, oldest first, a plain list.
package datacompanymonths

import (
	"go.laravel.com/web"

	"app/api"
	"app/dataapi"
	"app/datakeys"
)

// Index answers the company's months.
func Index(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	months, err := dataapi.Months(r, id)
	if err != nil {
		return web.Fail(err)
	}
	datakeys.Returned(r, len(months))
	return api.OK(months)
}
