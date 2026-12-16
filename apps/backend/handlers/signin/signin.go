// Package signin is the dashboard's sign-in page: Google or LinkedIn
// (handlers/providers), nothing else. Signing in starts a session (a cookie
// on our own origin).
package signin

import (
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/apitokens"
	"app/services"
	"app/signin"
)

// Show is the sign-in page.
func Show(r *web.Request) *web.Response {
	return inertia.Render("SignIn", FormProps(r))
}

// FormProps are what the sign-in form needs, on its page and as the first
// step of a guest's profile wizard (handlers/editprofile): the ways to sign
// in that are set up, by name, in the order the form shows them.
func FormProps(r *web.Request) inertia.Props {
	on := []string{}
	for _, provider := range signin.Providers {
		if providerOn(r, string(provider)) {
			on = append(on, string(provider))
		}
	}
	return inertia.Props{"providers": on}
}

// providerOn says whether "Continue with …" is set up (an empty client id
// still makes a client in the config, so it is checked too).
func providerOn(r *web.Request, name string) bool {
	switch name {
	case string(signin.Google):
		google := config.From(r).Social.Google
		return google != nil && google.ClientID != "" && google.ClientSecret != ""
	case string(signin.LinkedIn):
		return services.From(r).LinkedIn
	}
	return false
}

// SignedIn sends a person who just signed in on: to `to` when it is a path
// on this site (signin.LocalPath, never another site), else to the page
// they were stopped at (the intended page), else the dashboard.
func SignedIn(to string) *web.Response {
	if path, ok := signin.LocalPath(to); ok {
		return web.Redirect(path)
	}
	return auth.RedirectIntendedRoute("dashboard")
}

// Return is where "Sign in" on a public page (the job board) leads:
// /app/return?to=/jobs/…, behind sign-in, so a guest signs in first and is
// then sent back to the page they were on. Only a path on this site is
// followed; anything else goes to the dashboard.
func Return(r *web.Request) *web.Response {
	path, ok := signin.LocalPath(r.URL.Query().Get("to"))
	if !ok {
		return web.RedirectRoute("dashboard")
	}
	return web.Redirect(path)
}

// Destroy signs out.
func Destroy(r *web.Request) *web.Response {
	if err := apitokens.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("login")
}
