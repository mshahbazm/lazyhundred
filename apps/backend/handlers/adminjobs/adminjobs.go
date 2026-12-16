// Package adminjobs is the admin area's jobs: every job we hold, and one job.
package adminjobs

import (
	"context"
	"uuid"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/admin"
	"app/api"
	"app/handlers/jobpages"
	"app/posting"
)

// Index is every job, open or closed, filtered from the address: the job
// directory's filters (read as the Jobs page reads them), plus the state, the
// ATS and a company.
func Index(r *web.Request) *web.Response {
	filters := admin.JobFilters{Status: string(posting.Open)}
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}
	filters.Directory = jobpages.AddressFilters(r.URL.Query())
	props := inertia.Props{
		"filters": filters,
		"atss":    posting.ATSs,
		"rows": inertia.Scroll(func(ctx context.Context) (any, error) {
			return admin.Jobs(ctx, filters)
		}),
	}
	// The company filter shows the company's name.
	if id, err := uuid.Parse(filters.Company); err == nil {
		ref, err := admin.CompanyRefByID(r, id)
		if err != nil {
			return web.Fail(err)
		}
		if ref != nil {
			props["company"] = ref
		}
	}
	return inertia.Render("Admin/Jobs", props)
}

// Show is one job with everything we hold on it.
func Show(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	job, err := admin.FindJob(r, id)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Job", inertia.Props{"job": job})
}
