// Package support is the dashboard's subscription page and Stripe callbacks.
package support

import (
	"errors"
	"io"
	"net/http"

	"go.laravel.com/date"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/billing"
	"app/models"
	"app/plans"
	"app/services"
)

func Show(r *web.Request) *web.Response {
	linked, subscribed := false, false
	var interval plans.Interval
	if u := models.CurrentUser(r); u != nil {
		var err error
		interval = u.PlanDates().At(date.Now(r)).Interval
		linked, err = billing.HasCustomer(r, u.ID)
		if err == nil && linked {
			subscribed, err = billing.HasSubscription(r, u.ID)
		}
		if err != nil {
			return web.Fail(err)
		}
	}
	return inertia.Render("Support", inertia.Props{
		"subscribed":         subscribed,
		"interval":           interval,
		"weekly":             plans.Offers["weekly"].Cents,
		"monthly":            plans.Offers["monthly"].Cents,
		"ultra":              plans.Offers["ultra"].Cents,
		"monthlyAutoApplies": plans.All[plans.Ultra].MonthlyAutoApplies,
		"freeHours":          int(plans.FreeJobDelay.Hours()),
		"freeLimits":         plans.All[plans.Free],
		"proLimits":          plans.All[plans.Pro],
		"linked":             linked,
		"ready":              services.From(r).Billing != nil,
	})
}

func Checkout(r *web.Request) *web.Response {
	choice := r.PathValue("plan")
	switch choice {
	case "pass":
		choice = "weekly"
	case "starter":
		choice = "monthly"
	}
	return redirect(services.From(r).Billing.Checkout(r, models.CurrentUser(r).ID, choice))
}
func Portal(r *web.Request) *web.Response {
	return redirect(services.From(r).Billing.Portal(r, models.CurrentUser(r).ID))
}
func redirect(target string, err error) *web.Response {
	if err != nil || target == "" {
		return web.Invalid("billing", "UNAVAILABLE")
	}
	return inertia.Location(target)
}

func Webhook(r *web.Request) *web.Response {
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return web.NoContent().WithStatus(http.StatusBadRequest)
	}
	err = services.From(r).Billing.Event(r, body, r.Header.Get("Stripe-Signature"))
	switch {
	case errors.Is(err, billing.ErrSignature):
		return web.NoContent().WithStatus(http.StatusBadRequest)
	case errors.Is(err, billing.ErrUnavailable):
		return web.NoContent().WithStatus(http.StatusServiceUnavailable)
	case err != nil:
		return web.Fail(err)
	}
	return web.NoContent()
}
