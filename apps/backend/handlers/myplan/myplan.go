// Package myplan is the person's plan (GET /v1/me/plan): daily allowances and billing interval.
package myplan

import (
	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/api"
	"app/models"
)

// Show answers the plan status.
func Show(r *web.Request) *web.Response {
	status := models.CurrentUser(r).PlanDates().Status(date.Now(r))
	return api.OK(status)
}
