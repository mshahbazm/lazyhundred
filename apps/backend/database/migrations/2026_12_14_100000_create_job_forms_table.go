package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createJobFormsTable keeps each job's application form once, for everyone
// (forms.ForJob): read from the ATS at most once a day per job, however many
// people prepare it. Apart from app.jobs, which the crawler rewrites all the
// time, and only for jobs someone prepared. Each person's
// app.prepared_applications row keeps its own copy, with their answers.
//
// The foreign key takes a SHARE ROW EXCLUSIVE lock on app.jobs, which blocks
// the crawler's writes while held: only a moment, since the new table is
// empty and there is nothing to check, and lockTimeout gives up after 10s
// rather than queue every crawler write behind it.
func createJobFormsTable(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	return schema.Create(ctx, "app.job_forms", func(table *schema.Blueprint) {
		table.UUID("job_id").Primary()
		table.Foreign("job_id").References("app.jobs").CascadeOnDelete()
		// read, or unsupported (no form to read ahead of time); a failed read is never kept.
		table.Text("outcome")
		table.JSONB("questions").Default("[]")
		moment(table, "read_at")
	})
}
