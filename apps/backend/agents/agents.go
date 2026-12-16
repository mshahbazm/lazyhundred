// Package agents is how an AI app's access token is let into the API: Scope
// (global middleware on /v1) checks the token once per request and keeps the
// app to the MCP and the routes its tools call; the bearer guard
// (apitokens.User) then signs the request in as the person.
package agents

import (
	"context"
	"regexp"

	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/oauth"
	"app/services"
	"app/users"
)

const uuidRE = `[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`

var mcpPath = regexp.MustCompile(`^/v1/mcp/?$`)

// routes is everything an AI app may reach: the MCP, and exactly the routes
// its tools call (mcp/tools.go; the tools send the caller's token, so their
// requests pass here too). Nothing that changes the account, its connected
// apps, its full profile or a submission. A new tool that calls another route
// adds that route here.
var routes = []struct {
	method string
	path   *regexp.Regexp
}{
	{"*", mcpPath},
	{"GET", regexp.MustCompile(`^/v1/jobs/?$`)},
	{"GET", regexp.MustCompile(`^/v1/jobs/` + uuidRE + `/?$`)},
	{"POST", regexp.MustCompile(`^/v1/jobs/` + uuidRE + `/fit/?$`)},
	{"GET", regexp.MustCompile(`^/v1/fits/` + uuidRE + `/?$`)},
	{"GET", regexp.MustCompile(`^/v1/profile/applying/?$`)},
	{"PATCH", regexp.MustCompile(`^/v1/profile/applying/?$`)},
	{"GET", regexp.MustCompile(`^/v1/resumes/?$`)},
	{"GET", regexp.MustCompile(`^/v1/resumes/` + uuidRE + `/preview/?$`)},
	{"POST", regexp.MustCompile(`^/v1/resumes/upload/?$`)},
	{"POST", regexp.MustCompile(`^/v1/resumes/tailored/?$`)},
	{"GET", regexp.MustCompile(`^/v1/answers/?$`)},
	{"PUT", regexp.MustCompile(`^/v1/answers/?$`)},
	{"GET", regexp.MustCompile(`^/v1/pending-questions/?$`)},
	{"POST", regexp.MustCompile(`^/v1/pending-questions/` + uuidRE + `/answer/?$`)},
	{"DELETE", regexp.MustCompile(`^/v1/pending-questions/` + uuidRE + `/?$`)},
	{"GET", regexp.MustCompile(`^/v1/saved-jobs/?$`)},
	{"GET", regexp.MustCompile(`^/v1/apply/jobs/` + uuidRE + `/form/?$`)},
	{"PUT", regexp.MustCompile(`^/v1/apply/jobs/` + uuidRE + `/answers/?$`)},
	{"GET", regexp.MustCompile(`^/v1/apply/queue/?$`)},
	{"POST", regexp.MustCompile(`^/v1/apply/queue/?$`)},
	{"DELETE", regexp.MustCompile(`^/v1/apply/queue/` + uuidRE + `/?$`)},
}

func allowed(method, path string) bool {
	for _, r := range routes {
		if (r.method == "*" || r.method == method) && r.path.MatchString(path) {
			return true
		}
	}
	return false
}

// Scope is the global middleware for AI apps' tokens. A request whose bearer
// is a JWT is checked (signature, issuer, the MCP as audience, expiry, and
// the person's consent no newer than the token); a valid one is limited to
// `routes` (anything else is UNAUTHENTICATED). Those routes enforce the
// person's current plan. An invalid token passes on with no one signed in.
type Scope struct{}

func (Scope) Handle(r *web.Request, next web.Next) *web.Response {
	token := r.BearerToken()
	if !oauth.LooksLikeJWT(token) || !r.Is(api.Prefix[1:], api.Prefix[1:]+"/*") {
		return next(r)
	}
	agent, err := services.From(r).OAuth.Agent(r, token)
	if err != nil {
		return web.Fail(err)
	}
	if agent == nil {
		return next(r)
	}
	if !allowed(r.Method, r.URL.Path) {
		return web.Fail(api.Fail(api.Unauthenticated, "This access token is only valid for MCP"))
	}
	// Count the underlying tool calls, including direct API reads, once
	// per account across all apps. The MCP transport wraps those calls.
	if !mcpPath.MatchString(r.URL.Path) {
		if _, err := rate.Attempt(r, "mcp.tools|user:"+agent.User.ID.String(), rate.PerMinute(60)); err != nil {
			return web.Fail(err)
		}
	}
	users.NoteSeen(r, agent.User)
	return next(r.WithContext(context.WithValue(r.Context(), agentKey{}, agent)))
}

type agentKey struct{}

// From is the AI app the request comes from, or nil for anyone else. Routes
// that treat apps differently ask it: for an app, answers and pending
// questions leave out demographic questions, and answering or dismissing one
// is FORBIDDEN.
func From(ctx context.Context) *oauth.Agent {
	agent, _ := ctx.Value(agentKey{}).(*oauth.Agent)
	return agent
}

// User is the person an AI app's request acts for (the bearer guard's answer
// for a JWT), or nil.
func User(ctx context.Context) *models.User {
	if agent := From(ctx); agent != nil {
		return agent.User
	}
	return nil
}

// Is reports whether the request is an AI app's: such requests never read or
// write demographic answers (the answers and pending-questions routes ask).
func Is(ctx context.Context) bool {
	return From(ctx) != nil
}
