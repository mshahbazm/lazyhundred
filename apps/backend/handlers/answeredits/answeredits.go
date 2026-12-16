// Package answeredits saves the person's own changes to what their AI
// prepared, from the dashboard (PUT /app/applications/jobs/{jobId}/answers).
// Same rules as save_answers; the answers are the person's.
package answeredits

import (
	"go.laravel.com/web"

	"app/api"
	"app/apply"
	"app/handlers/preparedanswers"
	"app/models"
	"app/prepared"
)

// Update saves them, all or nothing; each refused answer comes back under its place (answers.3.value).
func Update(r *web.Request) *web.Response {
	body, err := r.JSON[preparedanswers.Body]()
	if err != nil {
		return web.Fail(err)
	}
	in, refused := body.Input()
	if len(refused) > 0 {
		return web.InvalidErrors(refused)
	}
	jobID, err := api.PageID(r, "jobId")
	if err != nil {
		return web.Fail(err)
	}
	if _, err := prepared.SaveAnswers(r, models.CurrentUser(r).ID, jobID, in, apply.ByPerson); err != nil {
		return api.FormFailure(err, "form")
	}
	return web.Back()
}
