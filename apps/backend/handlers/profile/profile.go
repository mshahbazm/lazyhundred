// Package profile is the person's profile document: GET and PUT /v1/profile.
package profile

import (
	"encoding/json"

	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/profile"
)

// Show answers the saved profile; NOT_FOUND before the first save.
func Show(r *web.Request) *web.Response {
	saved, err := profile.Get(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(saved)
}

// Save is PUT /v1/profile: the whole document, and the version it was loaded
// at (left out only for the very first save).
type Save struct {
	Data    json.RawMessage `json:"data"`
	Version *int            `json:"version"`
}

// Update saves the document exactly as sent. It is read from the raw body:
// the trimming middleware would otherwise rewrite the person's words.
func Update(r *web.Request) *web.Response {
	form, err := Read(r)
	if err != nil {
		return web.Fail(err)
	}
	saved, err := profile.Save(r, models.CurrentUser(r).ID, form.Data, form.Version)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(saved)
}

// Read reads and checks a Save from the body.
func Read(r *web.Request) (Save, error) {
	var form Save
	if err := r.JSONInto(&form); err != nil {
		return Save{}, err
	}
	if len(form.Data) == 0 || form.Data[0] != '{' {
		return Save{}, api.Invalid("data", "must be an object")
	}
	if form.Version != nil && *form.Version < 1 {
		return Save{}, api.Invalid("version", "must be a positive whole number")
	}
	return form, nil
}
