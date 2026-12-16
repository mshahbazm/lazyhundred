// Package applicationpages is the dashboard's Applications page
// (/app/applications): what the person's AI prepared (the apply queue), one
// open in a side panel, and everything sent (the tracker). The view, the
// filters and the open item are in the address.
package applicationpages

import (
	"slices"
	"strconv"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/prepared"
	"app/tracker"
)

// Sent applications are shown sentPage more at a time, up to sentMax.
const (
	sentPage = 25
	sentMax  = 500
)

// Index draws the page: ?view=sent&status=… for sent applications (cursor
// ?shown=50 for more), else the queue, ?open=<id> with one open. A guest
// gets an empty queue, and the page asks them to sign in.
func Index(r *web.Request) *web.Response {
	props := inertia.Props{"view": "queue", "status": nil, "open": nil}
	user := models.CurrentUser(r)
	if user == nil {
		props["queue"] = []prepared.Summary{}
		props["detail"] = nil
		return inertia.Render("Applications", props)
	}
	userID := user.ID
	q := r.URL.Query()
	if q.Get("view") == "sent" {
		props["view"] = "sent"
		var status *models.ApplicationStatus
		if s := models.ApplicationStatus(q.Get("status")); slices.Contains(tracker.Statuses, s) {
			status = &s
			props["status"] = s
		}
		// "Show more" asks for more in the address (?shown=50), so a reload or a status change
		// shows the same rows again.
		shown := sentPage
		if n, err := strconv.Atoi(q.Get("shown")); err == nil {
			shown = min(max(n, sentPage), sentMax)
		}
		items, next, err := tracker.List(r, userID, status, "", shown)
		if err != nil {
			return web.Fail(err)
		}
		if items == nil {
			items = []tracker.Application{}
		}
		props["sent"] = items
		props["more"] = next != nil && shown < sentMax
		return inertia.Render("Applications", props)
	}

	queue, err := prepared.List(r, userID, nil)
	if err != nil {
		return web.Fail(err)
	}
	props["queue"] = queue
	props["detail"] = nil
	if id, err := uuid.Parse(q.Get("open")); err == nil {
		props["open"] = id
		detail, err := prepared.Detail(r, userID, id)
		switch {
		case err == nil:
			props["detail"] = detail
		case !isNotFound(err):
			return web.Fail(err)
		}
	}
	return inertia.Render("Applications", props)
}

// isNotFound: the open item is gone (removed, or never theirs); the page says so.
func isNotFound(err error) bool {
	coded, ok := err.(*api.Error)
	return (ok && coded.Code == api.NotFound) || db.IsNotFound(err)
}
