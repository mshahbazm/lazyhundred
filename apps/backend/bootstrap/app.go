package bootstrap

import (
	"regexp"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/db/postgres"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/commands"
	"app/database/migrations"
	"app/database/schema"
	"app/database/seeders"
	"app/directory"
	"app/handlers/jobpages"
	"app/handlers/me"
	"app/jobs"
	"app/listeners"
	"app/mails"
	"app/models"
	"app/previews"
	"app/resources"
	"app/routes"
	"app/services"
	"app/signin"
	"app/users"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{
			Web:       routes.Web,
			API:       routes.API,
			Bare:      routes.Bare,
			APIPrefix: api.Prefix,
			// The path the Bun API answered on, so monitors keep working.
			Health: "/health",
		},
		Head:      previews.Defaults(),
		Configure: configure,
		Register: func(app *laravel.Registrar) error {
			env := app.Env()
			app.Mailer("mailroom", mails.Mailroom{
				URL: env.String("MAILROOM_URL", "https://mailroom.xvelopers.com"),
				Key: env.String("MAILROOM_API_KEY", ""),
			})
			// LinkedIn's "Sign In with LinkedIn using OpenID Connect": the
			// standard user info endpoint, whose email_verified says LinkedIn
			// confirmed the address.
			app.SocialProvider(signin.LinkedIn, social.OAuth2{
				AuthorizeURL: "https://www.linkedin.com/oauth/v2/authorization",
				TokenURL:     "https://www.linkedin.com/oauth/v2/accessToken",
				Scopes:       []string{"openid", "profile", "email"},
				ClientID:     env.String("LINKEDIN_CLIENT_ID", ""),
				ClientSecret: env.String("LINKEDIN_CLIENT_SECRET", ""),
				RedirectURI:  services.AppURL(env) + signin.CallbackPath(signin.LinkedIn),
				User:         social.UserInfo("https://api.linkedin.com/v2/userinfo"),
			})
			app.Middleware(func(m *laravel.Middleware) {
				// Behind Caddy: its X-Forwarded-* headers give the visitor's address
				// (rate limits) and say the request came over HTTPS (secure cookies,
				// https links). Empty = trust no one (local, no proxy).
				m.Proxies = env.List("TRUSTED_PROXIES")
				m.Global.Replace(cors(env))
				// OAuth discovery is public metadata any MCP app may read, from anywhere, without credentials.
				m.Global.Prepend(middleware.HandleCORS{Paths: []string{".well-known/*"}, AllowedOrigins: []string{"*"}, AllowedMethods: []string{"GET", "HEAD"}})
				m.Global.Append(agents.Scope{})
			})
			return nil
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			// The job board's guess at a visitor's country and its last search are written by the page itself.
			m.Replace(middleware.EncryptCookies{Except: []string{jobpages.HomeCookie, jobpages.SearchCookie}})
			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(inertia.Middleware{
				Share:     share,
				ErrorPage: "Error",
			})
		},
		Users:  []laravel.UserProvider{laravel.Users[models.User](users.Provider{})},
		Errors: web.Errors{Render: api.Render},
		Views:  resources.Views,

		Drivers:    []db.Driver{postgres.Driver},
		Migrations: migrations.All,
		Schema:     schema.Dumps,
		Seeders:    seeders.All,

		Commands:  commands.All,
		Schedule:  commands.Schedule,
		Listeners: listeners.All,
		Jobs:      jobs.All,
		Ticks: []laravel.Tick{{
			Name:          "flush-search-terms",
			Every:         time.Minute,
			When:          laravel.Host.IsServer,
			Run:           directory.FlushSearchTerms,
			RunOnShutdown: true,
		}},

		Services: laravel.BuildServices(services.New),
	}
}

// configure sets what the framework's env reading leaves out.
func configure(cfg *config.Config, env *config.Env) {
	// An S3 disk without a bucket is unavailable. This lets the crawler and
	// dashboard boot without credentials while keeping CVs off local storage.
	var files config.S3Disk
	if env.String("S3_ENDPOINT", "") != "" || env.String("S3_REGION", "") != "" ||
		env.String("S3_BUCKET", "") != "" || env.String("S3_ACCESS_KEY_ID", "") != "" ||
		env.String("S3_SECRET_ACCESS_KEY", "") != "" {
		files = config.S3Disk{
			Bucket:    env.Require("S3_BUCKET"),
			Region:    env.Require("S3_REGION"),
			Endpoint:  env.Require("S3_ENDPOINT"),
			PathStyle: env.Bool("S3_USE_PATH_STYLE_ENDPOINT", false),
			Credentials: config.AWSCredentials{
				AccessKeyID:     env.Require("S3_ACCESS_KEY_ID"),
				SecretAccessKey: env.Require("S3_SECRET_ACCESS_KEY"),
			},
		}
	}
	cfg.Filesystems.Disks["files"] = files
	cfg.Filesystems.Default = "files"

	// Google and LinkedIn send every sign-in back to the dashboard's address,
	// the one redirect URI each console allows.
	if google := cfg.Social.Google; google != nil {
		google.RedirectURI = services.AppURL(env) + signin.CallbackPath(signin.Google)
	}
}

// extensionOrigin is any Chrome extension's origin; the bearer token, not the
// origin, is what lets a request in.
var extensionOrigin = regexp.MustCompile(`^chrome-extension://[a-p]{32}$`)

// cors opens the JSON API to the dashboard's origins and to the extension.
// No cookies cross origins: the API signs in by bearer token only.
func cors(env *config.Env) middleware.HandleCORS {
	return middleware.HandleCORS{
		Paths:                 []string{api.Prefix[1:] + "/*"},
		AllowedOrigins:        env.List("TRUSTED_ORIGINS"),
		AllowedOriginPatterns: []*regexp.Regexp{extensionOrigin},
		ExposedHeaders:        []string{"Retry-After", "X-RateLimit-Limit", "X-RateLimit-Remaining"},
	}
}

// share is what every Inertia page gets: the signed-in person (the shell
// shows their name and plan). One-time messages travel in the page's own
// flash field (inertia.Flash).
func share(r *web.Request) (inertia.Props, error) {
	props := inertia.Props{"name": config.From(r).App.Name, "status": r.Session().Get("status")}
	if user := models.CurrentUser(r); user != nil {
		props["auth"] = inertia.Props{"user": me.From(user, date.Now(r))}
	}
	return props, nil
}
