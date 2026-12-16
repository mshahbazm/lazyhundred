// Package jobfits is POST /v1/jobs/{id}/fit: how well a directory job fits
// the signed-in person (package fit), `{ depth: quick | full }`; and
// GET /v1/fits/{id}, one of their fits, to follow a rating until it is done
// or failed.
package jobfits

import (
	"go.laravel.com/web"

	"app/api"
	"app/directory"
	"app/fit"
	"app/handlers/jobs"
	"app/models"
)

// Store is the person's fit for the job: the stored one while current, the
// rating already under way, or a new rating (status `rating`).
func Store(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[fit.DepthForm]()
	if err != nil {
		return web.Fail(err)
	}
	if fit.Cap.LimitFor(r, models.CurrentUser(r)) == 0 {
		return web.Fail(api.Fail(api.Forbidden, "Fit reports require Pro"))
	}
	job, err := directory.Find(r, jobs.Reader(r), id)
	if err != nil {
		return web.Fail(err)
	}
	result, err := fit.Score(r, models.CurrentUser(r), fit.ForJob(job), fit.DepthOf(form.Depth))
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(result)
}

// Show is one of the person's fits by id.
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if fit.Cap.LimitFor(r, models.CurrentUser(r)) == 0 {
		return web.Fail(api.Fail(api.Forbidden, "Fit reports require Pro"))
	}
	result, err := fit.Find(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(result)
}
