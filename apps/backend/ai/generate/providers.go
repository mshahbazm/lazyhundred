package generate

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Provider is a company whose models we call. A provider is on when this
// server has its key (Config.Keys).
type Provider string

const OpenAI Provider = "openai"

// providerInfo is what we know about one provider.
type providerInfo struct {
	name Provider
	// keyEnv is the environment variable holding its API key, the only
	// setting a provider has.
	keyEnv string
	// connect is its adapter, calling with key.
	connect func(key string) adapter
}

// The registry also restricts overrides and the local comparison command.
var providers = []providerInfo{
	{name: OpenAI, keyEnv: "OPENAI_API_KEY", connect: newOpenAI},
}

func providerOf(name Provider) (providerInfo, bool) {
	i := slices.IndexFunc(providers, func(p providerInfo) bool { return p.name == name })
	if i < 0 {
		return providerInfo{}, false
	}
	return providers[i], true
}

// Route is where a call goes: a provider and one of its models, written
// "provider:model" (openai:gpt-5.6-luna).
type Route struct {
	Provider Provider
	Model    string
}

func (r Route) String() string { return string(r.Provider) + ":" + r.Model }

// ParseRoute reads "provider:model". An unknown provider or a missing part is an error.
func ParseRoute(s string) (Route, error) {
	provider, model, ok := strings.Cut(strings.TrimSpace(s), ":")
	provider, model = strings.TrimSpace(provider), strings.TrimSpace(model)
	if !ok || provider == "" || model == "" {
		return Route{}, fmt.Errorf("isn't provider:model (e.g. openai:gpt-5.6-luna)")
	}
	if _, known := providerOf(Provider(provider)); !known {
		names := make([]string, len(providers))
		for i, p := range providers {
			names[i] = string(p.name)
		}
		return Route{}, fmt.Errorf("names the provider %q; known: %s", provider, strings.Join(names, ", "))
	}
	return Route{Provider: Provider(provider), Model: model}, nil
}

// adapter speaks one provider's API. Every adapter sends the same thing:
// our instructions, the data, the answer's strict JSON schema and the output
// cap, and on a retry the rejected answer and why.
type adapter interface {
	// send runs one attempt. An error means the request itself failed (the
	// network, the API); an answer that came back but isn't usable is a reply
	// with a failure.
	send(ctx context.Context, model string, req Request, retry *rejection) (reply, error)
	// body is the request as it is sent on a first attempt (for ai:compare --dry).
	body(model string, req Request) any
}

// rejection is a first answer we refused, and why: sent back on the retry.
type rejection struct{ answer, problem string }

// reply is what one attempt gave back.
type reply struct {
	text  string
	usage Usage
	// failure is why there is no answer to read: ReasonCutOff, ReasonFiltered,
	// ReasonResponseFailed or ReasonRefused. Empty when text is the answer.
	failure Reason
}

// message is how a retry tells the model what was wrong, for every provider.
func (r *rejection) message() string {
	return "Your answer was rejected: " + r.problem + ". Return a corrected answer."
}
