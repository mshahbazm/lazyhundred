package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// createPendingQuestionsTable is the questions met while filling a form that
// have no answer yet: one per person and normalized question.
func createPendingQuestionsTable(ctx context.Context) error {
	err := schema.Create(ctx, "app.pending_questions", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		table.Text("question")
		table.Text("question_norm")
		table.Text("type").Nullable()
		table.Text("field_context").Nullable()
		table.Text("job_url").Nullable()
		timestamps(table)

		table.Unique("user_id", "question_norm")
	})
	if err != nil {
		return err
	}
	// A choice question's options; null for a free-text one.
	_, err = db.Exec(ctx, "alter table app.pending_questions add column options text[]")
	return err
}
