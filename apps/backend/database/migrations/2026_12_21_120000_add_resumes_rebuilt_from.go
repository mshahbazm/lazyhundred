package migrations

import (
	"context"

	"go.laravel.com/db"
)

// addResumesRebuiltFrom links a CV built from an uploaded one (its "Edit in a
// design") to that upload, so editing the upload again opens the same CV.
func addResumesRebuiltFrom(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	_, err := db.Unprepared(ctx, `alter table app.resumes
		add column rebuilt_from uuid references app.resumes (id) on delete set null`)
	return err
}
