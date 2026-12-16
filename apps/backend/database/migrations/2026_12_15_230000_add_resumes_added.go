package migrations

import (
	"context"

	"go.laravel.com/db"
)

// addResumesAdded records what reading an uploaded CV put into the profile (resumes.Added) and whether the
// person has seen it. Nullable and defaulted: no row changes, so the lock is brief.
func addResumesAdded(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	_, err := db.Unprepared(ctx, `alter table app.resumes add column added jsonb, add column added_seen boolean not null default false`)
	return err
}
