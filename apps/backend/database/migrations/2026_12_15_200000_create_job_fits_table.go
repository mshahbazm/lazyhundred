package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createJobFitsTable keeps "how well does this job fit me?" (package fit):
// one row per person, job and depth (quick or full), so every client shows
// the same score and the AI runs once. job_key is "job:<id>" for a directory
// job, else the page's URL key (or the pasted text's hash). A row is current
// while the profile view and the job text it was scored on are unchanged
// (profile_hash, job_hash); a newer score overwrites it.
//
// The foreign key to app.jobs locks it a moment (lockTimeout, as
// job_forms): a fit goes with its job.
func createJobFitsTable(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	err := schema.Create(ctx, "app.job_fits", func(table *schema.Blueprint) {
		id(table)
		belongsTo(table, "user_id", "app.users").CascadeOnDelete()
		mayBelongTo(table, "job_id", "app.jobs").CascadeOnDelete()
		table.Text("job_key")
		table.Text("depth")
		table.SmallInteger("score")
		table.Text("verdict")
		table.JSONB("requirements").Default("[]")
		table.Text("profile_hash")
		table.Text("job_hash")
		timestamps(table)

		table.Unique("user_id", "job_key", "depth")
		table.Index("job_id")
	})
	if err != nil {
		return err
	}
	return textArrays(ctx, "app.job_fits", "strengths", "gaps")
}
