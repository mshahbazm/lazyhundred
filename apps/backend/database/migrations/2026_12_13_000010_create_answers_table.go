package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAnswersTable is each person's answer bank: one row per normalized
// question (per job for job-dependent ones, for_job_url), with every
// wording met (phrasings) and the jobs it was used on.
func createAnswersTable(ctx context.Context) error {
	err := schema.Create(ctx, "app.answers", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		table.Text("question")
		table.Text("question_norm")
		table.Text("for_job_url").Default("")
		table.Text("answer")
		table.Text("polished").Nullable()
		table.Text("answer_type").Default("text")
		table.Integer("times_used").Default(0)
		moment(table, "last_used_at").Nullable()
		timestamps(table)

		table.Unique("user_id", "question_norm", "for_job_url")
	})
	if err != nil {
		return err
	}
	return textArrays(ctx, "app.answers", "phrasings", "job_urls")
}
