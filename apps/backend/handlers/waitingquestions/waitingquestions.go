// Package waitingquestions answers or dismisses a waiting question from the
// dashboard's answers page.
package waitingquestions

import (
	"go.laravel.com/web"

	"app/api"
	"app/handlers/pendinganswers"
	"app/models"
	"app/pendingquestions"
)

// Store answers the question: the answer joins the bank, the question leaves.
func Store(r *web.Request) *web.Response {
	id, err := api.ID(r, "question")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[pendinganswers.Reply]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := pendingquestions.Answer(r, models.CurrentUser(r).ID, id, pendingquestions.Reply(form), false); err != nil {
		return api.FormFailure(err, "answer")
	}
	return web.Back()
}

// Destroy dismisses the question.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "question")
	if err != nil {
		return web.Fail(err)
	}
	if err := pendingquestions.Dismiss(r, models.CurrentUser(r).ID, id, false); err != nil {
		return api.FormFailure(err, "answer")
	}
	return web.Back()
}
