package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAICallsTable is the ledger of our own model calls: one row per
// attempt (purpose, prompt version, model, plan, tokens, cost, outcome),
// never the prompt or the answer.
func createAICallsTable(ctx context.Context) error {
	return schema.Create(ctx, "app.ai_calls", func(table *schema.Blueprint) {
		id(table)
		mayBelongTo(table, "user_id", "app.users").NullOnDelete()
		table.Text("plan").Nullable()
		table.Text("purpose")
		table.Integer("prompt_version")
		table.Text("model")
		table.Integer("attempt").Default(1)
		table.Text("outcome")
		table.Integer("input_tokens").Default(0)
		table.Integer("cached_input_tokens").Default(0)
		table.Integer("output_tokens").Default(0)
		table.Integer("reasoning_tokens").Default(0)
		table.Integer("cost_micro_usd").Nullable()
		table.Integer("duration_ms")
		table.Text("error").Nullable()
		table.JSONB("meta").Default("{}")
		createdAt(table)

		table.Index("user_id", "created_at")
		table.Index("purpose", "created_at")
	})
}
