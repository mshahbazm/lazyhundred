package routes

import (
	"net/http"
	"path"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/api"
	"app/handlers/about"
	"app/handlers/accounts"
	"app/handlers/admincompanies"
	"app/handlers/admindatakeys"
	"app/handlers/adminjobs"
	"app/handlers/adminlog"
	"app/handlers/adminoverview"
	"app/handlers/adminplans"
	"app/handlers/adminroles"
	"app/handlers/adminusers"
	"app/handlers/answerbank"
	"app/handlers/answeredits"
	"app/handlers/applicationpages"
	"app/handlers/applicationstatuses"
	"app/handlers/connect"
	"app/handlers/connectedapps"
	"app/handlers/cvdownloads"
	"app/handlers/cvs"
	"app/handlers/editprofile"
	"app/handlers/home"
	"app/handlers/jobbookmarks"
	"app/handlers/fitevidence"
	"app/handlers/jobfitchecks"
	"app/handlers/jobpages"
	"app/handlers/providers"
	"app/handlers/queueitems"
	"app/handlers/queueskips"
	"app/handlers/savedjobpages"
	"app/handlers/settings"
	signinpage "app/handlers/signin"
	"app/handlers/support"
	"app/handlers/waitingquestions"
	"app/limits"
	"app/oauth"
	"app/policies"
	"app/previews"
	"app/resources"
	"app/signin"
)

// Web is the dashboard (Inertia pages under /app, signed in by session) and
// the public job board (/ and /jobs/…), the same pages for guests and
// signed-in people.
func Web(route *routing.Router, cfg *config.Config) {
	jobsWeb(route, cfg.App.URL)
	private := head.Head{Robots: "noindex"}

	// An AI app's sign-in, on the dashboard's host where the person is signed
	// in: authorize, then the consent page (behind sign-in).
	route.Get(oauth.AuthorizePath, connect.Authorize)
	route.Middleware(auth.Authenticate{}).Group(func(signed *routing.Router) {
		signed.Get("/oauth/consent", connect.ShowConsent)
		signed.Post("/oauth/consent", connect.AnswerConsent)
		signed.Post("/oauth/consent/switch", connect.SwitchAccount)
	})

	app := route.Prefix("/app")
	app.Middleware(middleware.ThrottlePerMinute(120).WithBucket("extension.firefox")).
		Get("/auth/extension/firefox", providers.FirefoxChallenge)
	// providers.Browser checks the worker origin and custom header. No other
	// dashboard route is exempt from the framework's CSRF check.
	app.Middleware(middleware.ThrottlePerMinute(120).WithBucket("extension.session")).
		Post("/auth/extension/session", providers.Browser).Without(middleware.ValidateCSRFToken{})

	app.Middleware(auth.RedirectIfAuthenticated{}).Group(func(guest *routing.Router) {
		guest.Get("/sign-in", signinpage.Show).Name("login").WithHead(private).WithHead(previews.Page("sign-in", ""))
		for _, provider := range signin.Providers {
			guest.Get("/auth/"+string(provider), providers.Redirect(provider)).Name(string(provider))
		}
	})
	// "Continue with …" for the extension's window, and the provider's
	// callback for every sign-in (handlers/providers). Not guest routes: the
	// browser may be signed in to the dashboard already.
	for _, provider := range signin.Providers {
		app.Get("/auth/"+string(provider)+"/extension", providers.Extension(provider))
		route.Get(signin.CallbackPath(provider), providers.Callback(provider))
	}

	// Every place in the sidebar opens for guests too (capped like the board):
	// a page of the person's own data shows its empty state and asks them to
	// sign in, so a guest sees what LazyHundred does before having an account.
	// Everything that writes, downloads or reads an account stays behind sign-in.
	open := app.Middleware(limits.Guests{})
	public := open.WithHead(head.Head{Canonical: head.CurrentURL()})
	signed := app.Middleware(auth.Authenticate{})
	open.Get("", home.Show).Name("dashboard")
	public.Get("/about", about.Show).Name("about").WithHead(previews.Page("about", cfg.App.URL+"/app/about"))
	public.Get("/pro", support.Show).Name("support").WithHead(previews.Page("pro", cfg.App.URL+"/app/pro"))
	open.Get("/support", func(r *web.Request) *web.Response {
		to := *r.URL
		to.Path = "/app/pro"
		to.RawPath = ""
		return web.Redirect(to.RequestURI()).WithStatus(http.StatusMovedPermanently)
	})
	signed.Post("/support/checkout/{plan}", support.Checkout)
	signed.Post("/support/portal", support.Portal)
	public.Get("/mcp", connectedapps.Show).Name("mcp").WithHead(previews.Page("mcp", cfg.App.URL+"/app/mcp"))
	open.Get("/ai-apps", func(r *web.Request) *web.Response {
		to := *r.URL
		to.Path = "/app/mcp"
		to.RawPath = ""
		return web.Redirect(to.RequestURI()).WithStatus(http.StatusMovedPermanently)
	})
	signed.Delete("/mcp/{clientId}", connectedapps.Disconnect)
	// Older open dashboard tabs may still revoke access at the previous URL.
	signed.Delete("/ai-apps/{clientId}", connectedapps.Disconnect)
	open.Get("/cvs", cvs.Index).Name("cvs")
	open.Get("/cvs/new", cvs.New("all"))
	for _, format := range []string{"standard", "europass", "continental"} {
		open.Get("/cvs/new/"+format, cvs.New(format))
	}
	signed.Get("/cvs/{resume}/design", cvs.Design).WithHead(private)
	signed.Get("/cvs/{resume}/edit", cvs.EditContents).WithHead(private)
	// Guests can preview these pages, but their empty states don't belong in search.
	profileWeb(open.WithHead(private), signed)
	applyingWeb(open.WithHead(private), signed)

	signed.Get("/return", signinpage.Return).Name("sign-in.return")
	signed.Post("/sign-out", signinpage.Destroy).Name("sign-out")
	signed.Delete("/saved-jobs/{saved}", savedjobpages.Destroy)

	// Staff pages: everyone else gets a 404.
	signed.Prefix("/admin").Middleware(policies.AdminOnly{}).Group(func(admin *routing.Router) {
		admin.Get("", adminoverview.Show).Name("admin")
		admin.Get("/companies", admincompanies.Index).Name("admin.companies")
		admin.Get("/companies/{id}", admincompanies.Show).Name("admin.company")
		admin.Get("/jobs", adminjobs.Index).Name("admin.jobs")
		admin.Get("/jobs/{id}", adminjobs.Show).Name("admin.job")
		admin.Get("/users", adminusers.Index).Name("admin.users")
		admin.Get("/users/{id}", adminusers.Show).Name("admin.user")
		admin.Put("/users/{id}/role", adminroles.Update)
		admin.Put("/users/{id}/plan", adminplans.Update)
		admin.Get("/data-keys", admindatakeys.Index).Name("admin.data-keys")
		admin.Delete("/data-keys/{id}", admindatakeys.Destroy)
		admin.Get("/log", adminlog.Index).Name("admin.log")
	})

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}

// jobsWeb is the job board: the list at the site's front door (/, Caddy sends
// it here) and one job at /jobs/{id}-{slug} for everyone (guests capped by
// limits.Guests), the saved list, the Save button and "How well do I fit?"
// for signed-in people.
// The board's old addresses (the list at /jobs, everything under /app/jobs)
// move for good.
func jobsWeb(route *routing.Router, root string) {
	route.Middleware(limits.Guests{}).Group(func(board *routing.Router) {
		board.Get("/", jobpages.Index).Name("jobs").WithHead(previews.Page("home", root+"/"))
		for _, page := range resources.BrowsePages {
			board.Get(page.Path, jobpages.Browse(page)).WithHead(previews.Page("browse-"+path.Base(page.Path), root+page.Path))
			if page.Filter == "location" {
				// Keep old country links and their query strings working.
				route.Get("/jobs/in/"+path.Base(page.Path), func(r *web.Request) *web.Response {
					to := *r.URL
					to.Path, to.RawPath = page.Path, ""
					return web.Redirect(to.RequestURI()).WithStatus(http.StatusMovedPermanently)
				})
			}
		}
		board.Get("/jobs/{job}", jobpages.Show).Name("jobs.show")
	})
	route.Middleware(auth.Authenticate{}).Group(func(signed *routing.Router) {
		signed.Get("/jobs/saved", savedjobpages.Index).Name("jobs.saved").WithHead(previews.Page("saved", ""))
		signed.Post("/jobs/{job}/save", jobbookmarks.Store)
		signed.Delete("/jobs/{job}/save", jobbookmarks.Destroy)
		signed.Post("/jobs/{job}/fit", jobfitchecks.Store)
		signed.Post("/jobs/{job}/fit/evidence", fitevidence.Store)
	})
	route.Get("/jobs", jobpages.Moved)
	route.Get("/app/jobs", jobpages.Moved)
	route.Get("/app/jobs/{rest...}", jobpages.Moved)
}

// profileWeb is the person's profile, CVs and answers in the dashboard: the
// pages open to guests, every change behind sign-in.
func profileWeb(open, signed *routing.Router) {
	open.Get("/profile", editprofile.Show).Name("profile").WithHead(previews.Page("profile", ""))
	signed.Put("/profile", editprofile.Update).Limits(web.Limits{Fields: api.MaxDocumentFields})

	signed.Post("/cvs", cvs.Store)
	signed.Post("/cvs/master", cvs.Build)
	signed.Post("/cvs/tailored", cvs.Tailor) // capped inside: resumes.TailoringCap
	signed.Post("/cvs/{resume}/file", cvs.Render)
	signed.Post("/cvs/{resume}/read", cvs.Read)
	signed.Post("/cvs/{resume}/seen", cvs.Seen)
	signed.Patch("/cvs/{resume}", cvs.Update)
	signed.Delete("/cvs/{resume}", cvs.Destroy)
	signed.Get("/cvs/{resume}/file", cvdownloads.Show)

	// Answers are part of the profile: their page is under it, its old
	// address moves for good; the writes keep their own paths.
	open.Get("/profile/answers", answerbank.Index).Name("answers").WithHead(previews.Page("answers", ""))
	open.Get("/answers", answerbank.Moved)
	signed.Patch("/answers/{answer}", answerbank.Update)
	signed.Delete("/answers/{answer}", answerbank.Destroy)
	signed.Post("/waiting-questions/{question}/answer", waitingquestions.Store)
	signed.Delete("/waiting-questions/{question}", waitingquestions.Destroy)
}

// Guests can preview Applications. Settings and all changes require sign-in.
func applyingWeb(open, signed *routing.Router) {
	open.Get("/applications", applicationpages.Index).Name("applications").WithHead(previews.Page("applications", ""))
	signed.Post("/applications/queue", queueitems.Store)
	signed.Delete("/applications/queue/{id}", queueitems.Destroy)
	signed.Post("/applications/queue/{id}/skip", queueskips.Store)
	signed.Put("/applications/jobs/{jobId}/answers", answeredits.Update)
	signed.Patch("/applications/{id}", applicationstatuses.Update)

	signed.Get("/settings", settings.Show).Name("settings")
	signed.Patch("/settings", settings.Update)
	signed.Delete("/settings/account", accounts.Destroy)
}
