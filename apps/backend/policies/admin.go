// Package policies decides what a signed-in person may do (auth.Authorize).
// Ownership of personal rows is not a policy: every personal query is scoped
// by the user's id, so someone else's row is simply not found.
package policies

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/models"
)

// OpenAdmin lets staff into the admin area (the dashboard's /app/admin
// pages). Anyone else is told it doesn't exist.
func OpenAdmin() auth.Ability[models.User] {
	return func(_ context.Context, user *models.User) error {
		if !user.IsAdmin() {
			return auth.DenyAsNotFound()
		}
		return nil
	}
}

// AdminOnly is middleware for the admin area's routes: OpenAdmin, checked
// after sign-in.
type AdminOnly struct{}

func (AdminOnly) Handle(r *web.Request, next web.Next) *web.Response {
	if err := auth.Authorize(r, OpenAdmin()); err != nil {
		return web.Fail(err)
	}
	return next(r)
}
