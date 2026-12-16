// Package adminusers is the admin area's people: the list and one person.
package adminusers

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/admin"
	"app/api"
	"app/models"
	"app/plans"
)

// Index is everyone, newest first, filtered from the address.
func Index(r *web.Request) *web.Response {
	var filters admin.UserFilters
	if err := r.QueryInto(&filters); err != nil {
		return web.Fail(err)
	}
	if !plans.IsPlan(filters.Plan) {
		filters.Plan = ""
	}
	return inertia.Render("Admin/Users", inertia.Props{
		"filters": filters,
		"options": inertia.Props{"plans": admin.Plans},
		"rows": inertia.Scroll(func(ctx context.Context) (any, error) {
			return admin.Users(ctx, filters)
		}),
	})
}

// Show is one person in full, with the admin changes made to them.
func Show(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	user, err := admin.FindUser(r, id)
	if err != nil {
		return web.Fail(err)
	}
	log, err := admin.Log(r, &id, "")
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/User", inertia.Props{
		"user":   user,
		"log":    log.Data,
		"plans":  admin.Plans,
		"isSelf": models.CurrentUser(r).ID == id,
	})
}
