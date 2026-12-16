// Package home is /app: there is no page of its own here. The job board
// (/, the site's front door) is the dashboard's home (a guest's too); someone
// with nothing in their profile yet starts with the profile's first steps.
package home

import (
	"go.laravel.com/web"

	"app/models"
	"app/profile"
)

// Show sends the person on to their first page.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return web.Redirect("/")
	}
	started, err := profile.Started(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if !started {
		return web.Redirect("/app/profile")
	}
	return web.Redirect("/")
}
