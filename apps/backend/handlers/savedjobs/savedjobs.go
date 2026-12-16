// Package savedjobs is /v1/saved-jobs: jobs the person saved for later or
// dismissed (the extension's queue). Applied jobs live in /v1/applications.
package savedjobs

import (
	"strconv"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/models"
	"app/savedjobs"
)

// Index lists the person's saved jobs, newest first (`?status=saved|dismissed`,
// `cursor`, `limit` 1–100).
func Index(r *web.Request) *web.Response {
	q := agents.PageQuery(r)
	status := savedjobs.Status(q.Get("status"))
	if status != "" && status != savedjobs.Saved && status != savedjobs.Dismissed {
		return web.Invalid("status", "Use saved or dismissed")
	}
	limit := 25
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return web.Invalid("limit", "Use a whole number from 1 to 100")
		}
		limit = n
	}
	if len(q.Get("cursor")) > 200 {
		return web.Invalid("cursor", "Invalid cursor")
	}
	items, next, err := savedjobs.List(r, models.CurrentUser(r).ID, status, q.Get("cursor"), limit)
	if err != nil {
		return web.Fail(err)
	}
	return api.Page(items, next)
}

// SaveForm is a job page to save or dismiss. JobID, when sent, must be a job
// in the directory; otherwise it is found by URL.
type SaveForm struct {
	URL     string  `json:"url"`
	Title   *string `json:"title"`
	Company *string `json:"company"`
	Status  string  `json:"status"`
	JobID   *string `json:"jobId"`
}

func (f *SaveForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.URL, rule.Required, rule.URL, rule.Max(2000)),
		rule.Field(&f.Title, rule.Max(500)),
		rule.Field(&f.Company, rule.Max(500)),
		rule.Field(&f.Status, rule.Required, rule.In(string(savedjobs.Saved), string(savedjobs.Dismissed))),
		rule.Field(&f.JobID, rule.UUID),
	)
}

// Update saves (or dismisses) a job: PUT /v1/saved-jobs. One row per job, so
// saving again updates it.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[SaveForm]()
	if err != nil {
		return web.Fail(err)
	}
	in := savedjobs.Input{URL: form.URL, Title: form.Title, Company: form.Company, Status: savedjobs.Status(form.Status)}
	if form.JobID != nil {
		id := uuid.MustParse(*form.JobID)
		in.JobID = &id
	}
	saved, err := savedjobs.Save(r, models.CurrentUser(r).ID, in)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(saved)
}

// Destroy removes one saved row by its id.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := savedjobs.Delete(r, models.CurrentUser(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}

// DestroyForJob un-saves a directory job by its job id: the jobs list knows
// the job, not the saved row.
func DestroyForJob(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := savedjobs.Unsave(r, models.CurrentUser(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}
