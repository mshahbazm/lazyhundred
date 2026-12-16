package migrations

import (
	"context"

	"go.laravel.com/db"
)

// addAICallsProvider records which provider each model call went to
// (ai/generate: OpenAI or SubQ). Rows from before are null: they were all
// OpenAI's. A nullable column with no default changes no row, so the lock is brief.
func addAICallsProvider(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	_, err := db.Unprepared(ctx, `alter table app.ai_calls add column provider text`)
	return err
}
