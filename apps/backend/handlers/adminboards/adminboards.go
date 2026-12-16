// Package adminboards lists known job boards for private directory comparisons.
package adminboards

import (
	"go.laravel.com/web"

	"app/admin"
	"app/api"
)

// Index handles GET /v1/admin/boards behind the bearer and admin guards.
func Index(r *web.Request) *web.Response {
	q := r.URL.Query()
	rows, next, err := admin.Boards(r, q.Get("ats"), q.Get("cursor"))
	if err != nil {
		return web.Fail(err)
	}
	return api.Page(rows, next).WithHeader("Cache-Control", "private, no-store")
}
