package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createPreparedApplicationsTable is the apply queue: one application per
// person and job, prepared ahead (form, answers, CV, cover letter) and
// applied by the extension in a watched batch.
func createPreparedApplicationsTable(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	return schema.Create(ctx, "app.prepared_applications", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		belongsTo(table, "job_id", "app.jobs").CascadeOnDelete()
		mayBelongTo(table, "employer_id", "app.employers").NullOnDelete()
		table.Text("url")
		table.Text("ats").Nullable()
		table.Text("title").Nullable()
		table.Text("company").Nullable()
		table.Text("status").Default("preparing")
		table.Text("reason").Nullable()
		table.Text("form_source").Default("none")
		table.JSONB("questions").Default("[]")
		table.JSONB("answers").Default("[]")
		table.SmallInteger("gaps").Default(0)
		mayBelongTo(table, "resume_id", "app.resumes").NullOnDelete()
		table.Text("cover_letter").Nullable()
		table.Text("prepared_by").Nullable()
		mayBelongTo(table, "application_id", "app.applications").NullOnDelete()
		moment(table, "form_read_at").Nullable()
		moment(table, "queued_at").Nullable()
		moment(table, "started_at").Nullable()
		moment(table, "finished_at").Nullable()
		timestamps(table)

		table.Unique("user_id", "job_id")
		table.Index("user_id", "status", "queued_at")
		table.Index("user_id", "employer_id", "queued_at")
		table.Index("job_id")
		table.Index("resume_id")
		table.Index("application_id")
	})
}
