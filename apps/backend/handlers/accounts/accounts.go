// Package accounts deletes the person's account from the dashboard
// (DELETE /app/settings/account), with everything in it.
package accounts

import (
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"app/account"
	"app/models"
)

// Destroy deletes the account, signs out, and goes to the sign-in page.
func Destroy(r *web.Request) *web.Response {
	userID := models.CurrentUser(r).ID
	if err := account.Delete(r, userID); err != nil {
		return web.Fail(err)
	}
	if err := auth.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("login")
}
