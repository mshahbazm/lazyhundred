// Package adminplans puts a person on a plan: PUT /app/admin/users/{id}/plan.
// Logged in the admin log.
package adminplans

import (
	"errors"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/admin"
	"app/api"
	"app/models"
	"app/plans"
)

// Form is the plan and, for one that ends, how many days from now.
type Form struct {
	Plan plans.Plan `json:"plan"`
	Days *int       `json:"days"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Plan, rule.Required, rule.In(admin.Plans...)),
		rule.Field(&f.Days, rule.Between(1, 3650)),
	)
}

// Update sets the plan from now.
func Update(r *web.Request) *web.Response {
	id, err := api.PageID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	days := 0
	if form.Days != nil {
		days = *form.Days
	}
	actor := models.CurrentUser(r).ID
	err = admin.SetPlan(r, &actor, id, form.Plan, days)
	if errors.Is(err, admin.ErrSubscribed) {
		return web.Invalid("plan", "SUBSCRIPTION_MANAGED")
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
