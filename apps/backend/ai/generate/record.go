package generate

import (
	"context"
	"sync"

	"app/ai/prompts"
)

// Outcome is how a recorded attempt ended.
type Outcome string

const (
	OutcomeOK       Outcome = "ok"
	OutcomeRefused  Outcome = "refused"
	OutcomeRejected Outcome = "rejected"
	OutcomeError    Outcome = "error"
)

// Reason is why an attempt didn't end ok, as recorded: a fixed code, never
// the model's words or our check's details (those can echo the person's
// data). "api:<status>" for an API error, "api:timeout" when it timed out,
// "api:network" when it had no status.
type Reason string

const (
	ReasonRefused        Reason = "refused"
	ReasonAborted        Reason = "aborted"
	ReasonCutOff         Reason = "cut_off"
	ReasonFiltered       Reason = "filtered"
	ReasonResponseFailed Reason = "response_failed"
	ReasonInvalidJSON    Reason = "invalid_json"
	ReasonSchema         Reason = "schema"
	ReasonCheck          Reason = "check"
	ReasonInternal       Reason = "internal"
	ReasonAPITimeout     Reason = "api:timeout"
	ReasonAPINetwork     Reason = "api:network"
)

// Row is one row of app.ai_calls: one attempt at one model call. Never the
// prompt or the answer (they hold the person's data). Field for column:
//
//	user_id, plan, purpose, prompt_version, provider, model, attempt, outcome,
//	input_tokens, cached_input_tokens, output_tokens, reasoning_tokens,
//	cost_micro_usd, duration_ms, error, meta
//
// (id and created_at are the table's defaults).
type Row struct {
	UserID            *string
	Plan              *string
	Purpose           prompts.Purpose
	PromptVersion     int
	Provider          Provider
	Model             string
	Attempt           int
	Outcome           Outcome
	InputTokens       int64
	CachedInputTokens int64
	OutputTokens      int64
	ReasoningTokens   int64
	CostMicroUSD      *int64
	DurationMS        int64
	Error             *Reason
	Meta              map[string]any
}

// Recorder keeps the ledger of model calls (app.ai_calls). The app's
// database layer implements it.
type Recorder interface {
	// Plan is the plan in force for the person now (nil for none, or when
	// unknown). It only labels the rows: an error is ignored, never failing the call.
	Plan(ctx context.Context, userID string) (*string, error)
	// Record writes one row. An error is logged (without the row: its values
	// hold the person's data) and swallowed: losing a ledger row must never
	// fail the person's request.
	Record(ctx context.Context, row Row) error
}

// Caller is who a call is for and what about. Pass the same *Caller to every
// call of one task, so the plan is looked up once.
type Caller struct {
	// UserID is nil for calls on no one's behalf (a background job).
	UserID *string
	// Meta is recorded with each call: job id, application id, … Never personal data.
	Meta map[string]any

	planOnce sync.Once
	plan     *string
}

// ForUser is a caller acting for one person.
func ForUser(userID string, meta map[string]any) *Caller {
	return &Caller{UserID: &userID, Meta: meta}
}

// Background is a caller on no one's behalf.
func Background(meta map[string]any) *Caller {
	return &Caller{Meta: meta}
}

func (c *Caller) planFrom(ctx context.Context, r Recorder) *string {
	c.planOnce.Do(func() {
		if c.UserID == nil {
			return
		}
		if plan, err := r.Plan(ctx, *c.UserID); err == nil {
			c.plan = plan
		}
	})
	return c.plan
}
