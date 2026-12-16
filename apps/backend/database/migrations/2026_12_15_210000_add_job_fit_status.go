package migrations

import (
	"context"

	"go.laravel.com/db"
)

// addJobFitStatus makes a fit a queued piece of work (fit.Rating): a row is
// claimed as `rating` before our AI runs, then becomes `done` with its score
// or `failed` with the API error code that says why. Score and verdict are
// empty until it is done. Rows already there are done. The table is new and
// small; the lock is brief (lockTimeout).
func addJobFitStatus(ctx context.Context) error {
	if err := lockTimeout(ctx); err != nil {
		return err
	}
	_, err := db.Unprepared(ctx, `
		alter table app.job_fits
			add column status text not null default 'done',
			add column failure text,
			alter column score drop not null,
			alter column verdict drop not null`)
	return err
}
