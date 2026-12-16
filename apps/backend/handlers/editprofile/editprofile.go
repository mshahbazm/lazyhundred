// Package editprofile is the dashboard's profile page (/app/profile): the
// same document the extension edits, saved whole with the version it was
// loaded at.
package editprofile

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/api"
	profileapi "app/handlers/profile"
	signinpage "app/handlers/signin"
	"app/models"
	"app/profile"
	"app/resumes"
)

// Show is the page, with the saved profile (null before the first save) and
// the newest uploaded CV (null when there is none).
// A guest gets the profile wizard, whose first step makes their account: the
// sign-in form's props, and no profile.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		props := signinpage.FormProps(r)
		props["profile"] = nil
		return inertia.Render("Profile", props)
	}
	saved, err := profile.Find(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	// The newest uploaded CV: the wizard's CV step watches it being read.
	cv, err := resumes.Latest(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Profile", inertia.Props{"profile": saved, "cv": cv})
}

// Update saves the document exactly as sent; a save from elsewhere since it
// was loaded comes back as VERSION_CONFLICT under "version".
func Update(r *web.Request) *web.Response {
	form, err := profileapi.Read(r)
	if err != nil {
		return api.FormFailure(err, "data")
	}
	if _, err := profile.Save(r, models.CurrentUser(r).ID, form.Data, form.Version); err != nil {
		return api.FormFailure(err, "version")
	}
	return web.Back()
}
