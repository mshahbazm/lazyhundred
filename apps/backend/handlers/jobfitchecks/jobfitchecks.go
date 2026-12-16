// Package jobfitchecks is the job page's "How well do I fit?" in the
// dashboard: POST /jobs/{job}/fit `{ depth }` works out (or finds) the
// signed-in person's fit (package fit) and goes back to the page, which
// shows it (jobpages.Show's fit prop). A failure reaches the page as its
// code under "fit".
package jobfitchecks

import (
	"errors"
	"uuid"

	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/api"
	"app/directory"
	"app/fit"
	"app/handlers/jobs"
	"app/models"
)

func Store(r *web.Request) *web.Response {
	id, err := uuid.Parse(r.PathValue("job"))
	if err != nil {
		return web.Abort(404)
	}
	form, err := r.Validate[fit.DepthForm]()
	if err != nil {
		return web.Fail(err)
	}
	job, err := directory.Find(r, jobs.Reader(r), id)
	if err == nil {
		_, err = fit.Score(r, models.CurrentUser(r), fit.ForJob(job), fit.DepthOf(form.Depth))
	}
	if coded, ok := errors.AsType[*api.Error](err); ok {
		return web.Invalid("fit", string(coded.Code))
	}
	if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return web.Invalid("fit", string(api.RateLimited))
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
