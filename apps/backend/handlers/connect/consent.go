package connect

import (
	"net/url"

	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/apitokens"
	"app/models"
	"app/oauth"
	"app/services"
)

// consentPath is the consent page; the authorize request's query rides along.
const consentPath = "/oauth/consent"

// Authorize starts an app's sign-in (the authorize endpoint). Someone signed
// in who already allowed the app every scope it asks for goes straight back
// to it with a code; anyone else goes to the consent page, which signs them
// in first.
func Authorize(r *web.Request) *web.Response {
	s := services.From(r).OAuth
	req, redirect, err := s.ParseAuthorize(r, r.URL.Query())
	if err != nil {
		return refuse(r, s, req, redirect, err)
	}
	user := models.CurrentUser(r)
	if user != nil && req.Prompt != "consent" && req.Prompt != "login" {
		allowed, err := oauth.HasConsent(r, user.ID, req.Client, req.Scopes)
		if err != nil {
			return web.Fail(err)
		}
		if allowed {
			return answerWithCode(r, s, user, req)
		}
	}
	if req.Prompt == "none" {
		code := "consent_required"
		if user == nil {
			code = "login_required"
		}
		return web.Redirect(s.Refusal(req, &oauth.Error{Code: code, Description: "the person must answer on the consent page"}))
	}
	return web.Redirect(consentPath + "?" + r.URL.RawQuery)
}

// ShowConsent is the consent page: which app, where it returns, and Allow /
// Don't allow. An app is named plainly only when its sign-in returns to a
// known host or to this computer; any other reads "an app calling itself X",
// not verified, with the host it returns to.
func ShowConsent(r *web.Request) *web.Response {
	s := services.From(r).OAuth
	req, redirect, err := s.ParseAuthorize(r, r.URL.Query())
	if err != nil {
		return refuse(r, s, req, redirect, err)
	}
	user := models.CurrentUser(r)
	host, known := appTarget(req.Client.RedirectURIs)
	return inertia.Render("Connect", inertia.Props{
		"app":   nullable(req.Client.DisplayName()),
		"known": known,
		"host":  host,
		"email": user.Email,
		"query": r.URL.RawQuery,
	})
}

// consentForm is the consent page's answer: the authorize query it was shown
// for, and whether the person pressed Allow.
type consentForm struct {
	Query  string `json:"query"`
	Accept bool   `json:"accept"`
}

func (f *consentForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Query, rule.Required, rule.Max(8000)))
}

// AnswerConsent takes Allow or Don't allow and sends the person back to the
// app: with a code, or with access_denied. The request is checked again here,
// so a changed query is refused like any other.
func AnswerConsent(r *web.Request) *web.Response {
	form, err := r.Validate[consentForm]()
	if err != nil {
		return web.Fail(err)
	}
	q, err := url.ParseQuery(form.Query)
	if err != nil {
		return web.Fail(api.Fail(api.ValidationFailed, "bad query"))
	}
	s := services.From(r).OAuth
	req, redirect, err := s.ParseAuthorize(r, q)
	if err != nil {
		return refuse(r, s, req, redirect, err)
	}
	if !form.Accept {
		return inertia.Location(s.Refusal(req, &oauth.Error{Code: "access_denied", Description: "the person did not allow the app"}))
	}
	user := models.CurrentUser(r)
	if err := oauth.Allow(r, user.ID, req); err != nil {
		return web.Fail(err)
	}
	return answerWithCode(r, s, user, req)
}

// SwitchAccount signs out and opens the consent page again, which asks to sign in.
func SwitchAccount(r *web.Request) *web.Response {
	form, err := r.Validate[consentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if err := apitokens.Logout(r); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(consentPath + "?" + form.Query)
}

// answerWithCode sends the person back to the app with an authorization code.
func answerWithCode(r *web.Request, s *oauth.Server, user *models.User, req *oauth.AuthorizeRequest) *web.Response {
	code, err := oauth.IssueCode(r, user, req)
	if err != nil {
		return web.Fail(err)
	}
	return inertia.Location(s.Answer(req, url.Values{"code": {code}}))
}

// refuse answers a request that can't go on: back to the app when its
// address is trusted, else a page that says what went wrong.
func refuse(r *web.Request, s *oauth.Server, req *oauth.AuthorizeRequest, redirect bool, err error) *web.Response {
	e, ok := oauth.AsError(err)
	if !ok {
		return web.Fail(err)
	}
	if redirect {
		return inertia.Location(s.Refusal(req, e))
	}
	return inertia.Render("Connect", inertia.Props{"error": e.Code}).WithStatus(e.Status)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
