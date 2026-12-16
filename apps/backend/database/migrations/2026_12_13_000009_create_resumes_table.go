package migrations

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// createResumesTable is each person's CVs: an uploaded PDF (on the files
// disk, file_key) with its text, or one we generated (content), perhaps for
// one job. At most one is the default.
func createResumesTable(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	err := schema.Create(ctx, "app.resumes", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		table.Text("label")
		table.Text("source")
		table.Text("status").Nullable()
		table.Text("file_key").Nullable()
		table.Text("file_name").Nullable()
		table.Integer("size_bytes").Nullable()
		table.Text("text").Nullable()
		table.Text("text_redacted").Nullable()
		table.JSONB("content").Nullable()
		mayBelongTo(table, "job_id", "app.jobs").NullOnDelete()
		table.Text("template_id").Nullable()
		table.Boolean("is_default").Default(false)
		timestamps(table)

		table.Index("user_id")
		table.Index("job_id")
	})
	if err != nil {
		return err
	}
	if err := textArrays(ctx, "app.resumes", "tags"); err != nil {
		return err
	}
	_, err = db.Exec(ctx, "create unique index app_resumes_one_default_unique on app.resumes (user_id) where is_default")
	return err
}
