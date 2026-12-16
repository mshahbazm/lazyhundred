package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createApplicationsTable is the tracker: each application a person made,
// one row per person and job_key, with what was sent and where it stands.
func createApplicationsTable(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	return schema.Create(ctx, "app.applications", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		mayBelongTo(table, "job_id", "app.jobs").NullOnDelete()
		table.Text("job_key")
		table.Text("url")
		table.Text("url_key")
		table.Text("title").Nullable()
		table.Text("company").Nullable()
		table.Text("ats").Nullable()
		table.Text("status").Default("applied")
		table.Text("source")
		mayBelongTo(table, "resume_id", "app.resumes").NullOnDelete()
		table.Text("cover_letter").Nullable()
		table.JSONB("answers").Default("[]")
		table.Text("notes").Nullable()
		moment(table, "applied_at").Nullable()
		moment(table, "status_changed_at").UseCurrent()
		timestamps(table)

		table.Unique("user_id", "job_key")
		table.Index("user_id", "status")
		table.Index("user_id", "url_key")
		table.Index("user_id", "applied_at")
		table.Index("job_id")
	})
}
