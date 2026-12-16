// Package me is the signed-in person's own account: /v1/me.
package me

import (
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/account"
	"app/api"
	"app/models"
	"app/plans"
)

// Me is the account as clients see it (the Me contract in
// packages/shared/src/contracts/me.ts).
type Me struct {
	ID        uuid.UUID      `json:"id"`
	Email     string         `json:"email"`
	Name      string         `json:"name"`
	Image     *string        `json:"image"`
	Plan      plans.Plan     `json:"plan"`
	Locale    *string        `json:"locale"`
	Settings  map[string]any `json:"settings"`
	CreatedAt time.Time      `json:"createdAt"`
	IsAdmin   bool           `json:"isAdmin"`
}

// From maps a user to Me.
func From(u *models.User, now time.Time) Me {
	settings := u.Settings.V
	if settings == nil {
		settings = map[string]any{}
	}
	return Me{
		ID: u.ID, Email: u.Email, Name: u.Name, Image: u.Image, Plan: u.PlanDates().At(now).Plan,
		Locale: u.Locale, Settings: settings, CreatedAt: u.CreatedAt, IsAdmin: u.IsAdmin(),
	}
}

// Show answers the signed-in account.
func Show(r *web.Request) *web.Response {
	return api.OK(From(models.CurrentUser(r), date.Now(r)))
}

// Changes is PATCH /v1/me. settings are small UI preferences only, never an
// AI key (those stay in the browser).
type Changes struct {
	Name     validation.Sometimes[string]         `json:"name"`
	Locale   validation.Sometimes[*string]        `json:"locale"`
	Settings validation.Sometimes[map[string]any] `json:"settings"`
}

func (f *Changes) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(120)),
		rule.Field(&f.Locale, rule.In(account.Locales...)),
	)
}

// Update changes the account's name, language or preferences.
func Update(r *web.Request) *web.Response {
	form, err := r.Validate[Changes]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	values := db.Values{}
	if v, ok := form.Name.Get(); ok {
		values["name"] = v
	}
	if v, ok := form.Locale.Get(); ok {
		values["locale"] = v
	}
	if v, ok := form.Settings.Get(); ok {
		if v == nil {
			v = map[string]any{}
		}
		values["settings"] = db.NewJSON(v)
	}
	if len(values) > 0 {
		if err := model.Update(r, user, values); err != nil {
			return web.Fail(err)
		}
	}
	return api.OK(From(user, date.Now(r)))
}

// Destroy deletes the account and, by cascade, everything the person owns
// (profile, page, CVs, answers, applications, consents). The CV files go
// first: once the rows are gone nothing points at them.
func Destroy(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if err := account.Delete(r, user.ID); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}
