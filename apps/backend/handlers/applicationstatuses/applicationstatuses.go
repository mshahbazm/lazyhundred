// Package applicationstatuses moves a sent application on as the person
// hears back, from the dashboard (PATCH /app/applications/{id}).
package applicationstatuses

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/tracker"
)

// Move is the new status.
type Move struct {
	Status models.ApplicationStatus `json:"status"`
}

func (f *Move) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Status, rule.Required, rule.In(tracker.Statuses...)))
}

// Update sets it; the change is kept as an event.
func Update(r *web.Request) *web.Response {
	f, err := r.Validate[Move]()
	if err != nil {
		return web.Fail(err)
	}
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if _, err := tracker.Update(r, models.CurrentUser(r).ID, id, tracker.Change{Status: &f.Status}); err != nil {
		return api.FormFailure(err, "status")
	}
	return web.Back()
}
