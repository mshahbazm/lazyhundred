// Package queueitems puts a job in the apply queue from the dashboard, or
// takes one out (/app/applications/queue).
package queueitems

import (
	"uuid"

	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/prepared"
)

type queueJob struct {
	JobID uuid.UUID `json:"jobId"`
}

// Store queues one job (again). A refusal comes back under "queue" as its
// reason (daily_limit…), for the page to say.
func Store(r *web.Request) *web.Response {
	in, err := r.JSON[queueJob]()
	if err != nil {
		return web.Fail(err)
	}
	results, err := prepared.Queue(r, models.CurrentUser(r).ID, []uuid.UUID{in.JobID})
	if err != nil {
		return api.FormFailure(err, "queue")
	}
	if len(results) == 1 && !results[0].OK {
		return web.Invalid("queue", string(results[0].Reason))
	}
	return web.Back()
}

// Destroy takes an application out of the queue (not one sent, nor one open in the extension).
func Destroy(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := prepared.Remove(r, models.CurrentUser(r).ID, id); err != nil {
		return api.FormFailure(err, "remove")
	}
	return web.Back()
}
