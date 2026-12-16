package services

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/ai/generate"
	"app/ai/ledger"
	"app/billing"
	"app/embedding"
	"app/enrich"
	"app/oauth"
)

// Services are what handlers, jobs and commands share, built once per process.
type Services struct {
	Billing *billing.Stripe
	// App is the application itself: the MCP sends its tools' requests through it.
	App *laravel.App
	// OAuth is the authorization server AI apps connect through.
	OAuth *oauth.Server
	// AI is our own model calls; nil when no AI provider has a key
	// (OPENAI_API_KEY): features then answer AI_UNAVAILABLE,
	// or wait for it, as an uploaded CV does.
	AI *generate.Client
	// Enrich is the company-details enricher's settings (ENRICH_*).
	Enrich enrich.Config
	// Embedding is the settings for searching by meaning (EMBED_*), and Embed
	// its server's client: nil without EMBED_URL (searches then rank by
	// their words only, and there is no embedder to run).
	Embedding embedding.Config
	Embed     *embedding.Client
	// Rerank is the cross-encoder that re-orders a search's best jobs
	// (RERANK_URL); nil without it (searches then keep the fused order).
	Rerank *embedding.Reranker
	// DataPerMinute caps each data API key's requests per minute (a token bucket)
	// (DATA_RATE_PER_MINUTE, 120).
	DataPerMinute int
	// ExtensionIDs are our Chrome and Firefox extensions' ids (EXTENSION_IDS): the only
	// ones "Continue with Google" hands a token to.
	ExtensionIDs []string
	// LinkedIn says "Continue with LinkedIn" is set up (LINKEDIN_CLIENT_ID
	// and LINKEDIN_CLIENT_SECRET both set).
	LinkedIn bool
}

func New(env *config.Env, app *laravel.App) Services {
	embed := embedding.ConfigFrom(env)
	return Services{
		Billing: billing.New(env, AppURL(env)),
		App:     app,
		// API_URL is the address apps reach the API at (the token issuer and
		// the MCP); the person signs in and allows an app on APP_URL. The
		// signing keys are encrypted with APP_KEY.
		OAuth:         oauth.New(APIURL(env), AppURL(env)),
		AI:            generate.New(generate.ConfigFrom(env), ledger.Recorder{}),
		Enrich:        enrich.ConfigFrom(env),
		Embedding:     embed,
		Embed:         embedding.New(embed),
		Rerank:        embedding.NewReranker(embedding.RerankURLFrom(env)),
		ExtensionIDs:  env.List("EXTENSION_IDS"),
		LinkedIn:      env.String("LINKEDIN_CLIENT_ID", "") != "" && env.String("LINKEDIN_CLIENT_SECRET", "") != "",
		DataPerMinute: env.Value("DATA_RATE_PER_MINUTE", 120, positive("DATA_RATE_PER_MINUTE")),
	}
}

// APIURL is the address apps reach the API at: API_URL, else APP_URL (one
// address for everything).
func APIURL(env *config.Env) string {
	return strings.TrimRight(cmp.Or(env.String("API_URL", ""), AppURL(env)), "/")
}

// AppURL is the dashboard's address (APP_URL): every browser sign-in happens
// there (the dashboard's, the extension's Google window, an AI app's).
func AppURL(env *config.Env) string {
	return strings.TrimRight(env.String("APP_URL", "http://localhost:8000"), "/")
}

// positive reads a whole number of at least 1, or names the variable.
func positive(key string) func(string) (int, error) {
	return func(raw string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || n < 1 {
			return 0, fmt.Errorf("%s must be a whole number ≥ 1, got %q", key, raw)
		}
		return n, nil
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
