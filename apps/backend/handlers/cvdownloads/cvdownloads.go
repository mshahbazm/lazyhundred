// Package cvdownloads is GET /app/cvs/{resume}/file: sends the browser on to
// a short-lived link to the CV's file.
package cvdownloads

import (
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/resumes"
)

func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "resume")
	if err != nil {
		return web.Fail(err)
	}
	link, err := resumes.Download(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect(link.URL)
}
