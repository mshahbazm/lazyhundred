// Package limits caps how often a person may use a feature, by their plan
// (Daily), and how often someone who isn't signed in may read the public job
// board, by their address (Guests). Counts live in the cache store
// (CACHE_STORE=database: shared by every process, kept across deploys; the
// framework's rate limiter counts only in the default store). JobRead gives
// connected AI apps their own allowances for searches and job views.
package limits

import (
	"context"
	"fmt"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/api"
	"app/models"
)

// Daily lets each signed-in person use the routes it guards Free times a day
// on a free plan and Paid times on a paid one; then RATE_LIMITED with
// Retry-After. Put it after the route's sign-in middleware:
//
//	route.Middleware(limits.Daily{Bucket: "apply.form", Free: 150, Paid: 150}).Get("/jobs/{jobId}/form", applicationforms.Show)
//
// A route where only some requests cost (a stored answer is free, a new one
// runs the AI) calls Spend instead, at the moment the cost is certain.
type Daily struct {
	// Bucket names the count: routes with the same bucket share it.
	Bucket string
	Free   int
	Paid   int
}

func (d Daily) Handle(r *web.Request, next web.Next) *web.Response {
	limit := d.LimitFor(r, models.CurrentUser(r))
	if limit <= 0 {
		return web.Fail(api.Fail(api.Forbidden, "Requires Pro"))
	}
	return middleware.ThrottlePerDay(limit).WithBucket(d.Bucket).Handle(r, next)
}

// Spend counts one use by user now: a *rate.TooManyAttemptsError
// (RATE_LIMITED, with Retry-After) once the day's are used up.
func (d Daily) Spend(ctx context.Context, user *models.User) error {
	limit := d.LimitFor(ctx, user)
	if limit <= 0 {
		return api.Fail(api.Forbidden, "Requires Pro")
	}
	_, err := rate.Attempt(ctx, fmt.Sprintf("daily|bucket:%q|user:%s", d.Bucket, user.ID), rate.PerDay(limit))
	return err
}

// LimitFor returns the daily allowance enforced for this account.
func (d Daily) LimitFor(ctx context.Context, user *models.User) int {
	if user != nil && user.PlanDates().Paid(date.Now(ctx)) {
		return d.Paid
	}
	return d.Free
}

// Take is Spend for code that holds only the person's id (a queued job):
// the same count, so a cap means one thing wherever it is spent.
func (d Daily) Take(ctx context.Context, userID uuid.UUID) error {
	user, err := model.Find[models.User](ctx, userID)
	if err != nil {
		return err
	}
	return d.Spend(ctx, &user)
}
