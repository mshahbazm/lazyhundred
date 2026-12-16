// Package queueskips skips a queued application from the dashboard
// (POST /app/applications/queue/{id}/skip): it stays in the list as skipped.
package queueskips

import (
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/prepared"
)

// Store skips it.
func Store(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if _, err := prepared.RecordOutcome(r, models.CurrentUser(r).ID, id, prepared.Outcome{Kind: "skipped"}); err != nil {
		return api.FormFailure(err, "skip")
	}
	return web.Back()
}
