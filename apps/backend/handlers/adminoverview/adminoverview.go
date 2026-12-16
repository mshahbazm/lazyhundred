// Package adminoverview is the admin area's first page: the counts across
// LazyHundred and each ATS's crawl health.
package adminoverview

import (
	"context"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/admin"
)

// Show is the overview. The counts read every job, so they come deferred and
// are shared for a few minutes; ?fresh=1 ("Count again") works them out
// again unless they are only seconds old.
func Show(r *web.Request) *web.Response {
	fresh := r.URL.Query().Get("fresh") == "1"
	return inertia.Render("Admin/Overview", inertia.Props{
		"counts": inertia.Defer(func(ctx context.Context) (admin.Counts, error) {
			return admin.Snapshot(ctx, fresh)
		}),
	})
}
