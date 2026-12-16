// Package admindatakeys is buyers' data API keys in the admin area: the list
// with each key's use, and revoking one. Keys are made on the server
// (`data:key create`), so the secret is never shown in a browser.
package admindatakeys

import (
	"errors"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/admin"
	"app/api"
	"app/models"
)

// Index is every key, newest first.
func Index(r *web.Request) *web.Response {
	keys, err := admin.DataKeys(r)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/DataKeys", inertia.Props{"keys": keys})
}

// Destroy revokes a key at once.
func Destroy(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	actor := models.CurrentUser(r).ID
	err = admin.RevokeKey(r, &actor, id)
	if errors.Is(err, admin.ErrNoLiveKey) {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
