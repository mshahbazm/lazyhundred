// Package answerbank is the dashboard's answers page (/app/profile/answers,
// part of the profile): the waiting questions and the saved answers. Signed in here, the person sees
// all of theirs, demographic ones included; AI apps never do.
package answerbank

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/answers"
	"app/api"
	answerapi "app/handlers/answers"
	"app/models"
	"app/pendingquestions"
	"app/profile"
)

// Index is the page; a guest's has nothing in it and asks them to sign in.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return inertia.Render("Answers", inertia.Props{"answers": []answers.Answer{}, "pending": []pendingquestions.Question{}})
	}
	saved, err := answers.List(r, user.ID, false)
	if err != nil {
		return web.Fail(err)
	}
	waiting, err := pendingquestions.List(r, user.ID, false)
	if err != nil {
		return web.Fail(err)
	}
	// The profile's header is drawn above this page too.
	mine, err := profile.Find(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Answers", inertia.Props{"answers": saved, "pending": waiting, "profile": mine})
}

// Moved sends the page's old address (/app/answers) to its place under the
// profile for good, query and all.
func Moved(r *web.Request) *web.Response {
	to := *r.URL
	to.Path = "/app/profile/answers"
	to.RawPath = ""
	return web.Redirect(to.RequestURI()).WithStatus(301)
}

// Update edits a saved answer (the same form as PATCH /v1/answers/{answer}).
func Update(r *web.Request) *web.Response {
	id, err := api.ID(r, "answer")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[answerapi.Edit]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := answers.Update(r, models.CurrentUser(r).ID, id, form.Change()); err != nil {
		return api.FormFailure(err, "answer")
	}
	return web.Back()
}

// Destroy deletes a saved answer.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "answer")
	if err != nil {
		return web.Fail(err)
	}
	if err := answers.Delete(r, models.CurrentUser(r).ID, id); err != nil {
		return api.FormFailure(err, "answer")
	}
	return web.Back()
}
