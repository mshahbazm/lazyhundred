// Package applicationforms is a job's application form, prefilled
// (GET /v1/apply/jobs/{jobId}/form): get_application_form.
package applicationforms

import (
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/prepared"
)

// Show reads the form (from the ATS when due) and prefills it.
func Show(r *web.Request) *web.Response {
	jobID, err := api.ID(r, "jobId")
	if err != nil {
		return web.Fail(err)
	}
	form, err := prepared.GetForm(r, models.CurrentUser(r).ID, jobID)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(form)
}
