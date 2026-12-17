package generate

import (
	"fmt"
	"strings"

	"go.laravel.com/config"

	"app/ai/prompts"
)

// Every purpose uses OpenAI. AI_ROUTE_<PURPOSE> can select a different
// OpenAI model for one task.
var luna = Route{Provider: OpenAI, Model: "gpt-5.6-luna"}

var routes = map[prompts.Purpose]Route{
	prompts.PurposeReadResume:                luna,
	prompts.PurposeRateRelevance:             luna,
	prompts.PurposeReadJob:                   luna,
	prompts.PurposeRateRequirements:          luna,
	prompts.PurposeMatchProfile:              luna,
	prompts.PurposeTailorCV:                  luna,
	prompts.PurposeWriteCoverLetter:          luna,
	prompts.PurposeAdaptCoverLetter:          luna,
	prompts.PurposeAnswerQuestions:           luna,
	prompts.PurposeAnswerQuestionsWithLetter: luna,
	prompts.PurposePolishAnswer:              luna,
	prompts.PurposeClassifyCompany:           luna,
	prompts.PurposeAddExperience:             luna,
}

// Every prompt needs a route: a new purpose without one stops every build
// that runs, not a person's call later.
func init() {
	for _, p := range prompts.All {
		if _, ok := routes[p.Purpose]; !ok {
			panic(fmt.Sprintf("ai/generate: no route for the purpose %q (add it to routes)", p.Purpose))
		}
	}
}

// Config is what the server's environment says about AI.
type Config struct {
	// Keys are the providers' API keys (OPENAI_API_KEY); a
	// provider without one is off.
	Keys map[Provider]string
	// Routes override the table for some purposes (AI_ROUTE_<PURPOSE>).
	Routes map[prompts.Purpose]Route
}

// ConfigFrom reads the keys and the route overrides. A malformed override or
// an unknown provider stops the app at startup.
func ConfigFrom(env *config.Env) Config {
	cfg := Config{Keys: map[Provider]string{}, Routes: map[prompts.Purpose]Route{}}
	for _, p := range providers {
		if key := strings.TrimSpace(env.String(p.keyEnv, "")); key != "" {
			cfg.Keys[p.name] = key
		}
	}
	for _, p := range prompts.All {
		if r := env.Value(routeEnv(p.Purpose), Route{}, ParseRoute); r != (Route{}) {
			cfg.Routes[p.Purpose] = r
		}
	}
	return cfg
}

// routeEnv is the variable that overrides a purpose's route: AI_ROUTE_READ_JOB, …
func routeEnv(p prompts.Purpose) string {
	return "AI_ROUTE_" + strings.ToUpper(string(p))
}
