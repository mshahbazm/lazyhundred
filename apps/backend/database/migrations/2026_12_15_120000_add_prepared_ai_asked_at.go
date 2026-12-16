package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// addPreparedAIAskedAt notes when our AI was asked to answer what a prepared
// application's form left blank (prepared.Answering), so each form's
// questions are sent once: again only after the form is read again.
func addPreparedAIAskedAt(ctx context.Context) error {
	return schema.Alter(ctx, "app.prepared_applications", func(table *schema.Blueprint) {
		moment(table, "ai_asked_at").Nullable()
	})
}
