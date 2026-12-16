// Package admincompanies is the admin area's companies: the list and one company.
package admincompanies

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/admin"
	"app/api"
	"app/company"
	"app/posting"
)

// Index is every company, by open jobs or newest, filtered from the address.
func Index(r *web.Request) *web.Response {
	var filters admin.CompanyFilters
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Companies", inertia.Props{
		"filters": filters,
		"options": inertia.Props{"industries": company.Industries, "sizes": company.Sizes, "ats": posting.ATSs},
		"rows": inertia.Scroll(func(ctx context.Context) (any, error) {
			return admin.Companies(ctx, filters)
		}),
	})
}

// Show is one company in full.
func Show(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	c, err := admin.FindCompany(r, id)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Company", inertia.Props{"company": c})
}
