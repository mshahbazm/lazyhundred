// Package applystarts: the extension opened an application's page
// (POST /v1/apply/queue/{id}/start).
package applystarts

import (
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/prepared"
)

// Store marks the application as being applied to now.
func Store(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	plan, err := prepared.Start(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(plan)
}
