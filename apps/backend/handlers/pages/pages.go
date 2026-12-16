// Package pages is GET /v1/pages/{handle}: a published profile page, for
// anyone (no sign-in).
package pages

import (
	"strings"

	"go.laravel.com/web"

	"app/api"
	"app/profilepages"
)

// Show answers the published page with its hidden sections removed, and counts the view.
func Show(r *web.Request) *web.Response {
	handle := strings.ToLower(strings.TrimSpace(r.PathValue("handle")))
	if handle == "" || len(handle) > 60 {
		return web.Fail(api.Invalid("handle", "not a page address"))
	}
	page, err := profilepages.FindPublic(r, handle)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(page)
}
