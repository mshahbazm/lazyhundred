package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addAnswersPolishAskedFor keeps the answer our AI was last asked to polish
// (answers.Polishing), so the same answer is never sent twice: not after the
// model found nothing to clean up, nor after the person cleared the polish.
func addAnswersPolishAskedFor(ctx context.Context) error {
	return schema.Alter(ctx, "app.answers", func(table *schema.Blueprint) {
		table.Text("polish_asked_for").Nullable()
	})
}
