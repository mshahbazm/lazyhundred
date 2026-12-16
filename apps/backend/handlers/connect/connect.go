// Package connect is the HTTP side of the OAuth server AI apps connect
// through (the work is in package oauth): discovery, registration, the token
// endpoint, and the authorize → sign-in → consent pages. OAuth answers are
// the spec's JSON ({error, error_description}), not the API envelope: apps
// read them, not our clients.
package connect

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/oauth"
	"app/services"
)

// AuthorizationServer serves the authorization server metadata (RFC 8414 and
// OpenID discovery: the same document at each well-known path).
func AuthorizationServer(r *web.Request) *web.Response {
	return public(web.JSON(services.From(r).OAuth.Metadata()))
}

// ProtectedResource serves the MCP's protected resource metadata (RFC 9728).
func ProtectedResource(r *web.Request) *web.Response {
	return public(web.JSON(services.From(r).OAuth.ResourceMetadata()))
}

// JWKS serves the public keys our tokens are signed with.
func JWKS(r *web.Request) *web.Response {
	keys, err := services.From(r).OAuth.JWKS(r)
	if err != nil {
		return web.Fail(err)
	}
	return public(web.JSON(map[string]any{"keys": keys}))
}

// public marks a discovery answer as cacheable for a while.
func public(res *web.Response) *web.Response {
	return res.WithHeader("Cache-Control", "public, max-age=300")
}

// Register registers an app (RFC 7591), paced per address.
func Register(r *web.Request) *web.Response {
	if _, err := rate.Attempt(r, "oauth.register:"+r.IP(), rate.PerHour(oauth.RegistrationsPerHour)); err != nil {
		var limited *rate.TooManyAttemptsError
		if errors.As(err, &limited) {
			return web.JSON(oauth.Error{Code: "too_many_requests", Description: "too many registrations from this address: try again later"}).
				WithStatus(http.StatusTooManyRequests).
				WithHeader("Retry-After", strconv.Itoa(int(limited.RetryAfter.Seconds())+1))
		}
		return web.Fail(err)
	}
	in, err := r.Bind[oauth.Registration]()
	if err != nil {
		return failed(&oauth.Error{Code: "invalid_client_metadata", Description: "the registration is not valid JSON of the right shape", Status: 400})
	}
	out, err := services.From(r).OAuth.Register(r, in)
	if err != nil {
		return failed(err)
	}
	return noStore(web.JSON(out).WithStatus(http.StatusCreated))
}

// tokenForm is the token and revocation endpoints' form (RFC 6749 §4.1.3, §6; RFC 7009).
type tokenForm struct {
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	CodeVerifier string `json:"code_verifier"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
	// Resource is RFC 8707's: the MCP's address. A form keeps the last of
	// repeated keys, and we serve one resource, so one is read.
	Resource      string `json:"resource"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
	Token         string `json:"token"`
	TokenTypeHint string `json:"token_type_hint"`
}

// tokenRequest reads the form and the app's credentials (Basic or in the form).
func tokenRequest(r *web.Request) (oauth.TokenRequest, tokenForm, error) {
	form, err := r.Bind[tokenForm]()
	if err != nil {
		return oauth.TokenRequest{}, form, &oauth.Error{Code: "invalid_request", Description: "the request must be a form", Status: 400}
	}
	in := oauth.TokenRequest{
		GrantType:    form.GrantType,
		Code:         form.Code,
		RedirectURI:  form.RedirectURI,
		CodeVerifier: form.CodeVerifier,
		RefreshToken: form.RefreshToken,
		Scope:        form.Scope,
		Resources:    nonEmpty(form.Resource),
		ClientID:     form.ClientID,
		ClientSecret: form.ClientSecret,
		DPoP:         r.Header.Get("DPoP") != "",
	}
	if id, secret, ok := r.BasicAuth(); ok {
		// Basic credentials are form-encoded first (RFC 6749 §2.3.1).
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
		if (in.ClientID != "" && in.ClientID != id) || in.ClientSecret != "" {
			return in, form, &oauth.Error{Code: "invalid_request", Description: "send the client's credentials one way only", Status: 400}
		}
		in.ClientID, in.ClientSecret, in.Basic = id, secret, true
	}
	return in, form, nil
}

// Token is the token endpoint.
func Token(r *web.Request) *web.Response {
	in, _, err := tokenRequest(r)
	if err != nil {
		return failed(err)
	}
	tokens, err := services.From(r).OAuth.Token(r, in)
	if err != nil {
		return failed(err)
	}
	return noStore(web.JSON(tokens))
}

// Revoke is the revocation endpoint (RFC 7009): 200 whether or not the token existed.
func Revoke(r *web.Request) *web.Response {
	in, form, err := tokenRequest(r)
	if err != nil {
		return failed(err)
	}
	if err := services.From(r).OAuth.Revoke(r, in, form.Token); err != nil {
		return failed(err)
	}
	return noStore(web.JSON(map[string]any{}))
}

// failed answers an OAuth error in the spec's shape, anything else as ours.
func failed(err error) *web.Response {
	e, ok := oauth.AsError(err)
	if !ok {
		return web.Fail(err)
	}
	res := noStore(web.JSON(e).WithStatus(e.Status))
	if e.Code == "invalid_client" {
		res = res.WithHeader("WWW-Authenticate", `Basic realm="LazyHundred"`)
	}
	return res
}

func noStore(res *web.Response) *web.Response {
	return res.WithHeader("Cache-Control", "no-store").WithHeader("Pragma", "no-cache")
}

// knownHosts are hosts whose apps are who they say they are: only that
// company can receive the answer there.
var knownHosts = map[string]bool{"claude.ai": true, "claude.com": true, "chatgpt.com": true, "chat.openai.com": true}

// target is where an app's sign-in returns: the host to show, and whether
// the app's name can be trusted from it. Loopback is an app on this computer
// (Claude Code, Codex, Cursor's local sign-in…): only something the person
// runs can listen there. An app's own scheme (cursor://) any app can claim.
func target(redirectURI string) (host string, known bool) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", false
	}
	switch u.Scheme {
	case "http", "https":
		if h := u.Hostname(); h == "localhost" || h == "127.0.0.1" || h == "::1" {
			return "", true // the page says "this computer"
		}
		return u.Hostname(), u.Scheme == "https" && knownHosts[strings.ToLower(u.Hostname())]
	}
	return u.Scheme + "://", false
}

// appTarget is target over every redirect URI the app registered: once a
// person allows an app, later sign-ins skip this page whichever of its URIs
// they name, so the page must vouch for all of them. Known only when every
// one is; otherwise it shows every host they return to.
func appTarget(redirectURIs []string) (host string, known bool) {
	known = len(redirectURIs) > 0
	var hosts []string
	for _, uri := range redirectURIs {
		h, k := target(uri)
		known = known && k
		if h != "" && !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return strings.Join(hosts, ", "), known
}

// nonEmpty is s as a list: none when it is empty.
func nonEmpty(s string) []string {
	if s == "" {
		return nil
	}
	return []string{s}
}
