package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"app/ai/generate"
	"app/ai/ledger"
	"app/ai/prompts"
	"app/services"
)

// AICompare runs one purpose's sample through several routes and shows the
// answers side by side, to choose a purpose's route (ai/generate/routes.go):
// ai:compare <purpose> --routes openai:gpt-5.6-luna,openai:gpt-5.4-mini [--runs N] [--dry].
//
// The sample is real data from the local database (aiSampleData), run through
// the purpose's own task, so the prompt, the schema and our checks are what a
// person would meet. The calls go through generate like any other, ledgered
// in app.ai_calls (meta "compare"). The steps a task runs before the purpose
// (read_job before tailor_cv) run once, on their own routes, and every route
// gets the same result; the steps after it don't run. --dry prints each
// route's request instead and calls nothing. For local use: real calls cost money.
type AICompare struct {
	routes string
	runs   int
	dry    bool
}

func (*AICompare) Name() string { return "ai:compare" }
func (*AICompare) Description() string {
	return "Run one AI purpose on several models and show their answers, tokens, cost and time side by side"
}

func (a *AICompare) Flags(f *flag.FlagSet) {
	f.StringVar(&a.routes, "routes", "", "The `routes` to compare, provider:model, comma-separated (openai:gpt-5.6-luna,openai:gpt-5.4-mini)")
	f.IntVar(&a.runs, "runs", 1, "Run each route this many `times`")
	f.BoolVar(&a.dry, "dry", false, "Print each route's request and call nothing")
}

func (*AICompare) Arguments() []laravel.Argument {
	return []laravel.Argument{{Name: "purpose", Description: "What the call is for: " + purposeNames(), Required: true}}
}

// before are the calls a purpose's task makes first: they run once and are shared.
var before = map[prompts.Purpose][]prompts.Purpose{
	prompts.PurposeRateRequirements: {prompts.PurposeReadJob},
	prompts.PurposeMatchProfile:     {prompts.PurposeReadJob},
	prompts.PurposeTailorCV:         {prompts.PurposeReadJob, prompts.PurposeMatchProfile},
}

func (a *AICompare) Run(ctx context.Context, c *console.Console) error {
	// It reads the newest real profile and CV and sends them to the routes
	// given: only on a developer's machine, never a server's real people.
	if env := config.From(ctx).App.Env; env != config.Local {
		return fmt.Errorf("ai:compare runs only with APP_ENV=local (this is %q)", env)
	}
	purpose := prompts.Purpose(c.Args[0])
	if !slices.ContainsFunc(prompts.All, func(p prompts.Prompt) bool { return p.Purpose == purpose }) {
		return fmt.Errorf("no purpose %q: use one of %s", purpose, purposeNames())
	}
	if a.runs < 1 {
		return fmt.Errorf("--runs must be a whole number of at least 1")
	}
	var routes []generate.Route
	for part := range strings.SplitSeq(a.routes, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		r, err := generate.ParseRoute(part)
		if err != nil {
			return fmt.Errorf("--routes: %q %w", part, err)
		}
		routes = append(routes, r)
	}
	if len(routes) == 0 {
		return fmt.Errorf("--routes needs at least one provider:model")
	}
	sample, err := sampleFor(ctx, purpose)
	if err != nil {
		return err
	}
	if a.dry {
		for _, route := range routes {
			c.Line(c.Paint(console.Info, "===== "+route.String()))
			if err := sample.run(ctx, &dryRun{route: route, purpose: purpose, c: c}, sample.caller(route, 1)); err != nil && !errors.Is(err, errEnough) {
				c.Errorf("%s: %v", route, err)
			}
		}
		return nil
	}

	client := services.From(ctx).AI
	if client == nil {
		return generate.ErrUnavailable
	}
	calls := len(routes) * a.runs
	c.Warnf("About %d model calls for %s (%d routes × %d runs; up to twice that if answers are retried)%s. They cost money.",
		calls, purpose, len(routes), a.runs, beforeNote(purpose))

	shared := &sharedSteps{answers: map[string]json.RawMessage{}}
	var results []compareResult
	for _, route := range routes {
		for run := 1; run <= a.runs; run++ {
			res := compareResult{route: route, run: run}
			kept := &keptRows{purpose: purpose}
			g := &pinnedRoute{
				client: client.WithRecorder(teeRecorder{ledger.Recorder{}, kept}),
				route:  route, purpose: purpose, shared: shared,
			}
			err := sample.run(ctx, g, sample.caller(route, run))
			if errors.Is(err, errEnough) {
				err = nil
			}
			res.answer, res.took, res.rows, res.err = g.answer, g.took, kept.rows, cmpErr(err, g.answer)
			results = append(results, res)
			res.print(c)
		}
	}
	c.NewLine()
	c.Table([]string{"route", "run", "answer", "attempts", "tokens in", "out (reasoning)", "cost", "time"}, summaryRows(results))
	return nil
}

// cmpErr is the run's error worth showing: a task may swallow a failed call
// (AnswerQuestions answers "nothing"), so no answer is a failure too.
func cmpErr(err error, answer json.RawMessage) error {
	if err == nil && answer == nil {
		return errors.New("no acceptable answer")
	}
	return err
}

// errEnough stops a task once the purpose under comparison has answered:
// the calls after it would only cost.
var errEnough = errors.New("ai:compare: enough")

// pinnedRoute is the generator a compare run hands the task: the purpose
// goes to route; the steps before it run once on their own routes, shared
// by every route (so each answers the same input); the steps after it stop.
type pinnedRoute struct {
	client  *generate.Client
	route   generate.Route
	purpose prompts.Purpose
	shared  *sharedSteps

	ran    bool
	answer json.RawMessage
	took   time.Duration
}

func (p *pinnedRoute) Run(ctx context.Context, caller *generate.Caller, req generate.Request) (json.RawMessage, error) {
	// Answered or failed, the comparison has what it came for (a task may
	// carry on past a failed step with a fallback).
	if p.ran {
		return nil, errEnough
	}
	if req.Prompt.Purpose != p.purpose {
		return p.shared.run(ctx, p.client, caller, req)
	}
	p.ran = true
	started := time.Now()
	answer, err := p.client.RunOn(ctx, p.route, caller, req)
	p.took = time.Since(started)
	p.answer = answer
	return answer, err
}

// sharedSteps keeps the answers of the steps before the purpose, by purpose and input.
type sharedSteps struct {
	mu      sync.Mutex
	answers map[string]json.RawMessage
}

func (s *sharedSteps) run(ctx context.Context, g generate.Generator, caller *generate.Caller, req generate.Request) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := string(req.Prompt.Purpose) + "\x00" + req.Input
	if answer, ok := s.answers[key]; ok {
		return answer, nil
	}
	answer, err := g.Run(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	s.answers[key] = answer
	return answer, nil
}

// teeRecorder writes the ledger and also keeps the rows the run shows.
type teeRecorder struct {
	ledger generate.Recorder
	kept   *keptRows
}

func (t teeRecorder) Plan(ctx context.Context, userID string) (*string, error) {
	return t.ledger.Plan(ctx, userID)
}

func (t teeRecorder) Record(ctx context.Context, row generate.Row) error {
	t.kept.add(row)
	return t.ledger.Record(ctx, row)
}

// keptRows are one run's attempts at the purpose under comparison.
type keptRows struct {
	purpose prompts.Purpose
	rows    []generate.Row
}

func (k *keptRows) add(row generate.Row) {
	if row.Purpose == k.purpose {
		k.rows = append(k.rows, row)
	}
}

// compareResult is one run of one route.
type compareResult struct {
	route  generate.Route
	run    int
	answer json.RawMessage
	took   time.Duration
	rows   []generate.Row
	err    error
}

func (r compareResult) print(c *console.Console) {
	c.NewLine()
	c.Line(c.Paint(console.Info, fmt.Sprintf("===== %s, run %d", r.route, r.run)))
	for _, row := range r.rows {
		status := string(row.Outcome)
		if row.Error != nil {
			status += " (" + string(*row.Error) + ")"
		}
		c.Linef("attempt %d: %s, %d in / %d out (%d reasoning), %s, %.1fs", row.Attempt, status,
			row.InputTokens, row.OutputTokens, row.ReasoningTokens, dollars(row.CostMicroUSD), float64(row.DurationMS)/1000)
	}
	if r.err != nil {
		c.Errorf("%v", r.err)
	}
	if r.answer != nil {
		var pretty bytes.Buffer
		if json.Indent(&pretty, r.answer, "", "  ") == nil {
			c.Line(pretty.String())
		} else {
			c.Line(string(r.answer))
		}
	}
}

func summaryRows(results []compareResult) [][]string {
	rows := make([][]string, len(results))
	for i, r := range results {
		var in, out, reasoning, total int64
		priced := true
		attempts := make([]string, len(r.rows))
		for j, row := range r.rows {
			in, out, reasoning = in+row.InputTokens, out+row.OutputTokens, reasoning+row.ReasoningTokens
			if row.CostMicroUSD == nil {
				priced = false
			} else {
				total += *row.CostMicroUSD
			}
			attempts[j] = string(row.Outcome)
		}
		var cost *int64
		if priced {
			cost = &total
		}
		verdict := "passed our checks"
		if r.err != nil {
			verdict = "failed"
		}
		rows[i] = []string{r.route.String(), fmt.Sprint(r.run), verdict, strings.Join(attempts, ", "),
			fmt.Sprint(in), fmt.Sprintf("%d (%d)", out, reasoning), dollars(cost), fmt.Sprintf("%.1fs", r.took.Seconds())}
	}
	return rows
}

// dryRun prints the purpose's request as route would be sent it and answers
// every call with the smallest value that fits its schema.
type dryRun struct {
	route   generate.Route
	purpose prompts.Purpose
	c       *console.Console
	done    bool
}

func (d *dryRun) Run(_ context.Context, _ *generate.Caller, req generate.Request) (json.RawMessage, error) {
	if d.done {
		return nil, errEnough
	}
	if req.Prompt.Purpose == d.purpose {
		body, err := generate.RequestBody(d.route, req)
		if err != nil {
			return nil, err
		}
		out, err := json.MarshalIndent(body, "", "  ")
		if err != nil {
			return nil, err
		}
		d.c.Line(string(out))
		d.done = true
	}
	return json.Marshal(req.Output.Example())
}

func beforeNote(p prompts.Purpose) string {
	steps := before[p]
	if len(steps) == 0 {
		return ""
	}
	names := make([]string, len(steps))
	for i, s := range steps {
		names[i] = string(s)
	}
	return fmt.Sprintf(", plus %d once before it on their own routes (%s)", len(steps), strings.Join(names, ", "))
}

func purposeNames() string {
	names := make([]string, len(prompts.All))
	for i, p := range prompts.All {
		names[i] = string(p.Purpose)
	}
	return strings.Join(names, ", ")
}

// dollars is a cost in micro-dollars as US$, or "?" when the model has no price.
func dollars(micro *int64) string {
	if micro == nil {
		return "?"
	}
	return fmt.Sprintf("$%.6f", float64(*micro)/1e6)
}
