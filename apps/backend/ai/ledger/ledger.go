// Package ledger keeps the record of our model calls in app.ai_calls: one row
// per attempt, so we can see where AI money goes (by purpose, prompt version,
// provider, model, plan and person). It is the app's generate.Recorder (services.New
// wires it into the AI client every feature uses).
package ledger

import (
	"context"
	"time"

	"go.laravel.com/db"

	"app/ai/generate"
	"app/plans"
)

// Recorder writes to app.ai_calls and reads the plan from app.users.
type Recorder struct{}

var _ generate.Recorder = Recorder{}

// Plan is the plan in force for the person now; nil when there is no such person.
func (Recorder) Plan(ctx context.Context, userID string) (*string, error) {
	type row struct {
		Plan          plans.Plan `db:"plan"`
		PlanStartedAt time.Time  `db:"plan_started_at"`
		PlanExpiresAt *time.Time `db:"plan_expires_at"`
	}
	rows, err := db.Select[row](ctx, "select plan, plan_started_at, plan_expires_at from app.users where id = ?::uuid", userID)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	r := rows[0]
	plan := string(plans.Dates{Plan: r.Plan, StartedAt: r.PlanStartedAt, ExpiresAt: r.PlanExpiresAt}.At(time.Now()).Plan)
	return &plan, nil
}

// Record writes one attempt. Never the prompt or the answer: the row holds
// counts, a fixed error code and the caller's meta (ids only).
func (Recorder) Record(ctx context.Context, r generate.Row) error {
	var reason *string
	if r.Error != nil {
		s := string(*r.Error)
		reason = &s
	}
	_, err := db.Exec(ctx, `
		insert into app.ai_calls (user_id, plan, purpose, prompt_version, provider, model, attempt, outcome,
			input_tokens, cached_input_tokens, output_tokens, reasoning_tokens, cost_micro_usd, duration_ms, error, meta)
		values (?::uuid, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.UserID, r.Plan, string(r.Purpose), r.PromptVersion, string(r.Provider), r.Model, r.Attempt, string(r.Outcome),
		r.InputTokens, r.CachedInputTokens, r.OutputTokens, r.ReasoningTokens, r.CostMicroUSD, r.DurationMS,
		reason, db.NewJSON(r.Meta))
	return err
}
