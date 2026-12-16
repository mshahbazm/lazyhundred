// Package connectedapps lists and revokes MCP grants for the dashboard and extension.
package connectedapps

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/oauth"
	"app/plans"
	"app/services"
)

// Index lists the apps the person allowed, most recently allowed first.
func Index(r *web.Request) *web.Response {
	apps, err := oauth.ConnectedApps(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(apps)
}

// Destroy disconnects an app; one the person never allowed is NOT_FOUND.
func Destroy(r *web.Request) *web.Response {
	found, err := oauth.Disconnect(r, models.CurrentUser(r).ID, r.PathValue("clientId"))
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Fail(api.Fail(api.NotFound, "No such app"))
	}
	return api.OK(nil)
}

// Show makes the setup instructions public. Only the signed-in account can see its grants.
func Show(r *web.Request) *web.Response {
	apps := []oauth.ConnectedApp{}
	plan := plans.Free
	if user := models.CurrentUser(r); user != nil {
		plan = user.PlanDates().At(date.Now(r)).Plan
		var err error
		apps, err = oauth.ConnectedApps(r, user.ID)
		if err != nil {
			return web.Fail(err)
		}
	}
	return inertia.Render("Mcp", inertia.Props{
		"apps":     apps,
		"mcpUrl":   services.From(r).OAuth.Resource,
		"reads":    plans.All[plan].MCPReads,
		"pageSize": plans.MCPPageSize,
	})
}

// Disconnect is Destroy for the dashboard page: back to the list.
func Disconnect(r *web.Request) *web.Response {
	if _, err := oauth.Disconnect(r, models.CurrentUser(r).ID, r.PathValue("clientId")); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
