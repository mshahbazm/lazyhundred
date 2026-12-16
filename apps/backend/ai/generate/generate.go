// Package generate is the one place that calls an AI model. Every task
// (ai/tasks) goes through it: it sends the prompt and data, with strict
// structured output, to its configured OpenAI model (routes.go), checks the
// answer against the schema and the task's own rules, retries once with the
// reason when the answer breaks them, and records every attempt (provider,
// model, tokens, cost, outcome) through a Recorder into app.ai_calls.
package generate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/openai/openai-go/v3"

	"app/ai/prompts"
	"app/ai/schema"
)

var (
	// ErrUnavailable: this server has no provider's key (OPENAI_API_KEY). Features answer AI_UNAVAILABLE.
	ErrUnavailable = errors.New("AI is not configured on this server (OPENAI_API_KEY)")
	// ErrFailed: no acceptable answer came back. Features answer AI_FAILED.
	ErrFailed = errors.New("AI gave no acceptable answer")
)

const (
	// attempts is the first try plus one retry with the reason the first answer was wrong.
	attempts = 2
	// requestTimeout is long enough for a full CV rewrite. The SDK retries a
	// timeout, network error or 429/5xx once more itself. Only the outcome of
	// that pair is recorded, so a timed-out request the provider still
	// finished (and billed) is missing from the ledger.
	requestTimeout = 120 * time.Second
	// recordTimeout bounds a ledger write, which runs even after the caller left.
	recordTimeout = 5 * time.Second
	// maxProblems is how many schema problems go back to the model on a retry.
	maxProblems = 5
)

// Effort is how hard a reasoning model thinks ("minimal", "low", "medium",
// "high", …). Not every model takes every value. Empty: the model's default.
type Effort string

// Request is one structured call: a prompt, the data it reads, the shape of the answer.
type Request struct {
	Prompt prompts.Prompt
	// Input is the data the prompt works on (usually JSON). Never instructions.
	Input string
	// Output is the answer's shape. Its root must be an object.
	Output *schema.Schema
	// Check holds our own rules on top of the shape (e.g. "every work id must
	// exist in the profile"), for an answer that fits Output. It returns why
	// the answer is wrong ("" when it is fine); a wrong answer is retried once
	// with the reason, wrong twice fails the call. An error is a bug on our side.
	Check func(answer json.RawMessage) (problem string, err error)
	// MaxOutputTokens is the most the answer may cost, reasoning included. Set
	// it well above a normal answer: an answer cut off at the cap fails the call.
	MaxOutputTokens int64
	Effort          Effort
}

// Generator runs one structured call and returns the checked answer's JSON.
// *Client is the real one; a dry run can stand in for it.
type Generator interface {
	Run(ctx context.Context, caller *Caller, req Request) (json.RawMessage, error)
}

// Call is a Request whose answer is read into T (the Go shape of Output).
type Call[T any] struct {
	Prompt          prompts.Prompt
	Input           string
	Output          *schema.Schema
	Check           func(T) string
	MaxOutputTokens int64
	Effort          Effort
}

// Generate runs a typed call through g. It fails with ErrFailed when no
// acceptable answer came back (and when ctx was cancelled); any other error
// is a bug on our side.
func Generate[T any](ctx context.Context, g Generator, caller *Caller, call Call[T]) (T, error) {
	var zero T
	req := Request{
		Prompt: call.Prompt, Input: call.Input, Output: call.Output,
		MaxOutputTokens: call.MaxOutputTokens, Effort: call.Effort,
	}
	if call.Check != nil {
		req.Check = func(raw json.RawMessage) (string, error) {
			var v T
			if err := json.Unmarshal(raw, &v); err != nil {
				return "", fmt.Errorf("%s: answer fits the schema but not its Go type: %w", call.Prompt.Purpose, err)
			}
			return call.Check(v), nil
		}
	}
	raw, err := g.Run(ctx, caller, req)
	if err != nil {
		return zero, err
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return zero, fmt.Errorf("%s: answer fits the schema but not its Go type: %w", call.Prompt.Purpose, err)
	}
	return v, nil
}

// Client calls the providers this server has keys for, and records every attempt.
type Client struct {
	adapters map[Provider]adapter
	routes   map[prompts.Purpose]Route
	recorder Recorder
}

// New is our AI, or nil when this server has no provider's key (features then
// answer AI_UNAVAILABLE).
func New(cfg Config, recorder Recorder) *Client {
	c := &Client{adapters: map[Provider]adapter{}, routes: map[prompts.Purpose]Route{}, recorder: recorder}
	for _, p := range providers {
		if key := cfg.Keys[p.name]; key != "" {
			c.adapters[p.name] = p.connect(key)
		}
	}
	if len(c.adapters) == 0 {
		return nil
	}
	for purpose, table := range routes {
		wanted := table
		if r, ok := cfg.Routes[purpose]; ok {
			wanted = r
		}
		c.routes[purpose] = wanted
	}
	return c
}

// WithRecorder is the same client recording through r instead (ai:compare
// keeps each attempt it shows).
func (c *Client) WithRecorder(r Recorder) *Client {
	return &Client{adapters: c.adapters, routes: c.routes, recorder: r}
}

// Require is the AI for services that need it, or ErrUnavailable.
func Require(c *Client) (Generator, error) {
	if c == nil {
		return nil, ErrUnavailable
	}
	return c, nil
}

// Run sends req on its purpose's route (routes.go).
func (c *Client) Run(ctx context.Context, caller *Caller, req Request) (json.RawMessage, error) {
	r, ok := c.routes[req.Prompt.Purpose]
	if !ok {
		return nil, fmt.Errorf("ai/generate: no route for the purpose %q", req.Prompt.Purpose)
	}
	return c.RunOn(ctx, r, caller, req)
}

// RunOn sends req on route, whatever its purpose's route is (ai:compare),
// retrying once with the reason when the answer breaks the schema or Check,
// and records each attempt. ErrUnavailable when route's provider has no key here.
func (c *Client) RunOn(ctx context.Context, route Route, caller *Caller, req Request) (json.RawMessage, error) {
	api, ok := c.adapters[route.Provider]
	if !ok {
		p, _ := providerOf(route.Provider)
		return nil, fmt.Errorf("%w: no %s", ErrUnavailable, p.keyEnv)
	}
	plan := caller.planFrom(ctx, c.recorder)
	failed := fmt.Errorf("%w: %s", ErrFailed, req.Prompt.Purpose)

	var retry *rejection
	for attempt := 1; attempt <= attempts; attempt++ {
		started := time.Now()
		record := func(outcome Outcome, usage Usage, reason Reason) {
			c.record(ctx, Row{
				UserID: caller.UserID, Plan: plan, Purpose: req.Prompt.Purpose, PromptVersion: req.Prompt.Version,
				Provider: route.Provider, Model: route.Model, Attempt: attempt, Outcome: outcome,
				InputTokens: usage.InputTokens, CachedInputTokens: usage.CachedInputTokens,
				OutputTokens: usage.OutputTokens, ReasoningTokens: usage.ReasoningTokens,
				CostMicroUSD: CostMicroUSD(route, usage), DurationMS: time.Since(started).Milliseconds(),
				Error: reasonOrNil(reason), Meta: metaOf(caller),
			})
		}

		got, err := api.send(ctx, route.Model, req, retry)
		if err != nil {
			reason, ours := apiReason(ctx, err)
			record(OutcomeError, Usage{}, reason)
			if ours {
				// Not from the API: a bug on our side or in the SDK, passed on as one.
				return nil, err
			}
			return nil, failed
		}
		// Cut off at the cap, filtered, failed or refused: the same request
		// would end the same way, so no retry.
		if got.failure == ReasonRefused {
			record(OutcomeRefused, got.usage, ReasonRefused)
			return nil, failed
		}
		if got.failure != "" {
			record(OutcomeError, got.usage, got.failure)
			return nil, failed
		}

		problem, reason, err := read(got.text, req)
		if err != nil {
			// A bug in a task's check: recorded, then passed on as our own error.
			record(OutcomeError, got.usage, ReasonInternal)
			return nil, err
		}
		if problem == "" {
			record(OutcomeOK, got.usage, "")
			return json.RawMessage(got.text), nil
		}
		record(OutcomeRejected, got.usage, reason)
		// The details go back to the model only, never to the ledger.
		retry = &rejection{answer: got.text, problem: problem}
	}
	return nil, failed
}

// RequestBody is req as route's provider would be sent it on a first attempt
// (ai:compare --dry). It needs no key and calls nothing.
func RequestBody(route Route, req Request) (any, error) {
	p, ok := providerOf(route.Provider)
	if !ok {
		return nil, fmt.Errorf("no provider %q", route.Provider)
	}
	return p.connect("").body(route.Model, req), nil
}

// read checks a completed answer: the JSON, the schema, then the task's own
// rules. It returns the problem to send back ("" when acceptable) and its code.
func read(text string, req Request) (problem string, reason Reason, err error) {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return "the answer was not valid JSON", ReasonInvalidJSON, nil
	}
	if issues := req.Output.Problems(v, maxProblems); len(issues) > 0 {
		return "the answer did not match the schema: " + strings.Join(issues, "; "), ReasonSchema, nil
	}
	if req.Check == nil {
		return "", "", nil
	}
	problem, err = req.Check(json.RawMessage(text))
	if err != nil || problem == "" {
		return "", "", err
	}
	return problem, ReasonCheck, nil
}

func (c *Client) record(ctx context.Context, row Row) {
	if c.recorder == nil {
		return
	}
	// Recorded even when the caller left: the attempt may still be billed.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	if err := c.recorder.Record(ctx, row); err != nil {
		// No row values or ids: they hold the person's data.
		slog.Error("ai_ledger_failed", "purpose", row.Purpose, "error", fmt.Sprintf("%T", err))
	}
}

// apiReason is a failed request as a ledger code, and whether the error is
// ours (not from the API or the network) and must be passed on as it is.
// Every adapter speaks through the OpenAI SDK, so its error type covers them all.
func apiReason(ctx context.Context, err error) (Reason, bool) {
	if ctx.Err() != nil {
		return ReasonAborted, false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ReasonAPITimeout, false
	}
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		if apiErr.StatusCode == 0 {
			return ReasonAPINetwork, false
		}
		return Reason(fmt.Sprintf("api:%d", apiErr.StatusCode)), false
	}
	var netErr net.Error
	var urlErr *url.Error
	if errors.As(err, &netErr) || errors.As(err, &urlErr) {
		if netErr != nil && netErr.Timeout() {
			return ReasonAPITimeout, false
		}
		return ReasonAPINetwork, false
	}
	return ReasonInternal, true
}

func reasonOrNil(r Reason) *Reason {
	if r == "" {
		return nil
	}
	return &r
}

// metaOf is the caller's meta, recorded as {} when there is none (the column is not null).
func metaOf(c *Caller) map[string]any {
	if c.Meta == nil {
		return map[string]any{}
	}
	return c.Meta
}
