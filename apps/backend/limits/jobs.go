package limits

import (
	"go.laravel.com/date"
	"go.laravel.com/middleware"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/agents"
	"app/models"
	"app/plans"
)

type JobRead string

const (
	JobSearch JobRead = "jobs.list"
	JobView   JobRead = "jobs.get"
)

// Handle runs after bearer sign-in. An agent's searches and detail reads
// have their own budgets so a busy app can't exhaust the extension's.
func (j JobRead) Handle(r *web.Request, next web.Next) *web.Response {
	if !agents.Is(r) {
		return middleware.ThrottlePerDay(1000).WithBucket(string(j)).Handle(r, next)
	}
	plan := models.CurrentUser(r).PlanDates().At(date.Now(r)).Plan
	reads := plans.All[plan].MCPReads
	minute, day := reads.SearchesPerMinute, reads.SearchesPerDay
	if j == JobView {
		minute, day = reads.JobViewsPerMinute, reads.JobViewsPerDay
	}
	return middleware.ThrottlePerMinute(minute).WithLimits(rate.PerDay(day)).
		WithBucket("mcp."+string(j)).Handle(r, next)
}
