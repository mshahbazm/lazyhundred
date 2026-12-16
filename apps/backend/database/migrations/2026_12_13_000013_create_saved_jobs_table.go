package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createSavedJobsTable is jobs each person saved for later or dismissed, one
// row per person and job_key ("job:<id>" for a directory job, else the
// page's URL key). The crawler never deletes a saved job.
func createSavedJobsTable(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	return schema.Create(ctx, "app.saved_jobs", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		mayBelongTo(table, "job_id", "app.jobs").NullOnDelete()
		table.Text("job_key")
		table.Text("url")
		table.Text("url_key")
		table.Text("title").Nullable()
		table.Text("company").Nullable()
		table.Text("status").Default("saved")
		timestamps(table)

		table.Unique("user_id", "job_key")
		table.Index("user_id", "url_key")
		table.Index("job_id")
	})
}
