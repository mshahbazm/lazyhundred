// Package settings is the dashboard's Settings page (/app/settings): the
// account's name and language, the plan in force, and leaving.
package settings

import (
	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/account"
	"app/billing"
	"app/models"
	"app/services"
)

// Show draws the signed-in person's account and plan.
func Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	status := user.PlanDates().Status(date.Now(r))
	linked, err := billing.HasSubscription(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	customer := linked
	if !customer {
		customer, err = billing.HasCustomer(r, user.ID)
		if err != nil {
			return web.Fail(err)
		}
	}
	return inertia.Render("Settings", inertia.Props{
		"ready":    services.From(r).Billing != nil,
		"customer": customer,
		"linked":   linked,
		"plan":     status,
	})
}

// Change is a new name, or a new language (either may be left out).
type Change struct {
	Name   validation.Sometimes[string] `json:"name"`
	Locale validation.Sometimes[string] `json:"locale"`
}

func (f *Change) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Locale, rule.Required, rule.In(account.Locales...)),
	)
}

// Update saves what was sent.
func Update(r *web.Request) *web.Response {
	f, err := r.Validate[Change]()
	if err != nil {
		return web.Fail(err)
	}
	userID := models.CurrentUser(r).ID
	if name, ok := f.Name.Get(); ok {
		if err := account.Rename(r, userID, name); err != nil {
			return web.Fail(err)
		}
	}
	if locale, ok := f.Locale.Get(); ok {
		if err := account.SetLocale(r, userID, locale); err != nil {
			return web.Fail(err)
		}
	}
	return web.Back()
}
