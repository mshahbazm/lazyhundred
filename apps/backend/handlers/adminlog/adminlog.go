// Package adminlog is the admin log: every change staff made, newest first.
package adminlog

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/admin"
)

// Index is the log, a page at a time.
func Index(r *web.Request) *web.Response {
	var q struct {
		Cursor string `json:"cursor"`
	}
	if err := r.QueryInto(&q); err != nil {
		return web.Fail(err)
	}
	return inertia.Render("Admin/Log", inertia.Props{
		"rows": inertia.Scroll(func(ctx context.Context) (any, error) {
			return admin.Log(ctx, nil, q.Cursor)
		}),
	})
}
