package providers

import (
	"crypto/rand"
	"crypto/subtle"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/web"

	"app/api"
	"app/apitokens"
	"app/services"
	"app/signin"
)

// A moz-extension origin is random per installation. It cannot identify
// our add-on. Send a short-lived proof to its allowlisted identity redirect
// and require it back with the same dashboard cookie on the session POST.
const firefoxKey = "signin.firefox"

type firefoxProof struct {
	ID      string
	Code    string
	Expires time.Time
}

var firefoxOrigin = regexp.MustCompile(`^moz-extension://[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

func FirefoxChallenge(r *web.Request) *web.Response {
	redirect := r.URL.Query().Get("redirect")
	id := signin.FirefoxRedirect(redirect, services.From(r).ExtensionIDs)
	if id == "" {
		return web.Fail(api.Fail(api.Forbidden, "Not one of our extensions"))
	}
	code := rand.Text()
	r.Session().Put(firefoxKey, firefoxProof{id, code, date.Now(r).Add(time.Minute)})
	return web.Redirect(redirect+"#proof="+code).WithHeader("Cache-Control", "no-store")
}

func browserID(r *web.Request) string {
	origin := r.Header.Get("Origin")
	ids := services.From(r).ExtensionIDs
	if id, ok := strings.CutPrefix(origin, "chrome-extension://"); ok && len(id) == 32 && slices.Contains(ids, id) {
		return id
	}
	if firefoxOrigin.MatchString(origin) {
		proof, ok := r.Session().Pull[firefoxProof](firefoxKey)
		if ok && proof.Expires.After(date.Now(r)) && slices.Contains(ids, proof.ID) &&
			subtle.ConstantTimeCompare([]byte(proof.Code), []byte(r.Header.Get("X-LazyHundred-Proof"))) == 1 {
			return proof.ID
		}
	}
	return ""
}

// Browser is a credentialed POST from the extension worker on the dashboard
// host. Instead of the page's CSRF token, check the caller with browserID and
// require a non-simple header. Never enable cross-origin web access here.
func Browser(r *web.Request) *web.Response {
	id := browserID(r)
	action := r.Header.Get("X-LazyHundred-Session")
	if id == "" || (action != "sync" && action != "sign-out") {
		return web.Fail(api.Fail(api.Forbidden, "Not one of our extensions"))
	}
	user, token, err := apitokens.BrowserSession(r, id, action == "sign-out")
	if err != nil {
		return web.Fail(err)
	}
	var session any
	if user != nil {
		session = map[string]any{
			"userId": user.ID.String(), "email": user.Email, "name": user.Name, "token": token,
			"access": user.PlanDates().At(date.Now(r)),
		}
	}
	return api.OK(session).WithHeader("Cache-Control", "no-store")
}
