// Package jobbookmarks is the dashboard's Save button on a job: POST
// /jobs/{job}/save saves it, DELETE takes it off the saved list.
package jobbookmarks

import (
	"errors"
	"uuid"

	"go.laravel.com/web"

	"app/api"
	"app/directory"
	"app/handlers/jobs"
	"app/models"
	"app/savedjobs"
)

// Store saves the job, as its page in the directory says it.
func Store(r *web.Request) *web.Response {
	id, err := uuid.Parse(r.PathValue("job"))
	if err != nil {
		return web.Abort(404)
	}
	job, err := directory.Find(r, jobs.Reader(r), id)
	if err != nil {
		return fail(err)
	}
	_, err = savedjobs.Save(r, models.CurrentUser(r).ID, savedjobs.Input{
		URL: job.URL, Title: &job.Title, Company: &job.Employer.Name, Status: savedjobs.Saved, JobID: &job.ID,
	})
	if err != nil {
		return fail(err)
	}
	return web.Back()
}

// Destroy un-saves the job.
func Destroy(r *web.Request) *web.Response {
	id, err := uuid.Parse(r.PathValue("job"))
	if err != nil {
		return web.Abort(404)
	}
	// Already off the list (another tab, the extension): nothing to do.
	if err := savedjobs.Unsave(r, models.CurrentUser(r).ID, id); err != nil && !notFound(err) {
		return web.Fail(err)
	}
	return web.Back()
}

// fail: a job that isn't there is a 404 page, like any other.
func fail(err error) *web.Response {
	if notFound(err) {
		return web.Abort(404)
	}
	return web.Fail(err)
}

func notFound(err error) bool {
	var coded *api.Error
	return errors.As(err, &coded) && coded.Code == api.NotFound
}
