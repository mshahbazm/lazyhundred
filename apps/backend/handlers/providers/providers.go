// Package providers is "Continue with Google" and "Continue with LinkedIn",
// the only ways to sign in, for the dashboard and for the extension. Every
// sign-in runs on the dashboard's address (APP_URL): it starts there and the
// provider sends it back to signin.CallbackPath there, the one redirect URI
// each console allows. A sign-in the extension's window began ends at the
// extension's identity redirect with a token. Both start the dashboard session.
package providers

import (
	"errors"
	"net/url"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/api"
	"app/apitokens"
	signinpage "app/handlers/signin"
	"app/models"
	"app/services"
	"app/signin"
)

// extensionKey is the session key holding the extension's address, for a
// sign-in its window began.
const extensionKey = "signin.extension"

// returnKey is the session key holding where a dashboard sign-in goes on to
// (`?to=`, a path on this site), kept across the trip to the provider.
const returnKey = "signin.return"

// Redirect is the dashboard's "Continue with <provider>". `?to=/app/profile`
// (the profile wizard's) brings the person back there, signed in or not;
// only a path on this site is kept (signin.LocalPath).
func Redirect(provider social.Provider) web.Handler {
	return func(r *web.Request) *web.Response {
		r.Session().Forget(extensionKey)
		if to, ok := signin.LocalPath(r.URL.Query().Get("to")); ok {
			r.Session().Put(returnKey, to)
		} else {
			r.Session().Forget(returnKey)
		}
		return social.Redirect(r, provider)
	}
}

// Extension starts "Continue with <provider>" for the extension. It runs in a
// browser identity window. The callback sends the window to its redirect
// with `#token=…`. Only our own extensions (EXTENSION_IDS) may receive
// a token, so a stranger's page can't harvest one.
func Extension(provider social.Provider) web.Handler {
	return func(r *web.Request) *web.Response {
		target, _ := signin.ExtensionRedirect(r.URL.Query().Get("redirect"), services.From(r).ExtensionIDs)
		if target == nil {
			return web.Fail(api.Fail(api.Forbidden, "Not one of our extensions"))
		}
		r.Session().Put(extensionKey, target.String())
		return social.Redirect(r, provider)
	}
}

// Callback is where the provider sends the person back: to the extension
// with a token, or signed in to the dashboard. Not a guest route: the person
// may be signed in already (switching accounts, or the extension's window in
// a browser signed in to the dashboard).
func Callback(provider social.Provider) web.Handler {
	return func(r *web.Request) *web.Response {
		extension, _ := r.Session().Pull[string](extensionKey)
		back, _ := r.Session().Pull[string](returnKey)
		profile, err := social.User(r, provider)
		if errors.Is(err, social.ErrDenied) {
			profile, err = nil, nil
		} else if err != nil {
			return web.Fail(err)
		}
		var user *models.User
		if profile != nil {
			if user, err = signin.SocialUser(r, profile); err != nil {
				return web.Fail(err)
			}
		}
		if extension != "" {
			return toExtension(r, extension, user)
		}
		if user == nil {
			if profile != nil {
				inertia.Flash(r, "error", "noEmail") // a word key the page translates
			}
			// Back to the form they started from: the sign-in page, or the
			// page that sent them (the profile wizard), which shows it too.
			if to, ok := signin.LocalPath(back); ok {
				return web.Redirect(to)
			}
			return web.RedirectRoute("login")
		}
		if err := auth.Login(r, user, false); err != nil {
			return web.Fail(err)
		}
		return signinpage.SignedIn(back)
	}
}

// toExtension ends the extension's sign-in: a new token for the person (or
// the reason it failed) in its address's fragment, which never reaches a
// server and which chrome.identity hands straight to the extension. The
// address is checked again: EXTENSION_IDS may have changed meanwhile.
func toExtension(r *web.Request, raw string, person *models.User) *web.Response {
	target, id := signin.ExtensionRedirect(raw, services.From(r).ExtensionIDs)
	if target == nil {
		return web.Fail(api.Fail(api.Forbidden, "Not one of our extensions"))
	}
	if person == nil {
		target.Fragment = "error=signin_failed"
		return web.Redirect(target.String())
	}
	token, err := apitokens.SignInExtension(r, person, id)
	if err != nil {
		return web.Fail(err)
	}
	target.Fragment = "token=" + url.QueryEscape(token)
	return web.Redirect(target.String())
}
