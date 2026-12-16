package migrations

import (
	"context"

	"go.laravel.com/db"
)

// recountEmployerOpenJobs sets every employer's open_jobs from its open jobs,
// once. It was written only by the enricher's facts round, so it lagged the
// crawler (a company page showed 5 while its board held 52); the crawler now
// keeps it in step on every save that opens or closes a job
// (employers.RefreshPlaces). Only rows whose count is off are written, and
// updated_at is left alone (the count isn't what the company says).
func recountEmployerOpenJobs(ctx context.Context) error {
	_, err := db.Unprepared(ctx, `
		update app.employers e set open_jobs = coalesce(n.open, 0)
		from app.employers x
		left join (select employer_id, count(*)::int as open from app.jobs where status = 'open' group by employer_id) n
			on n.employer_id = x.id
		where e.id = x.id and e.open_jobs is distinct from coalesce(n.open, 0);
	`)

	return err
}
