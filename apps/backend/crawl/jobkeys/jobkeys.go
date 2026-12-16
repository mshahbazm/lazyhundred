// Package jobkeys keeps people's saved jobs and applications pointing at a
// job that exists: a row keyed to a job ("job:<id>") goes back to its page's
// key (url_key) when the job is deleted.
package jobkeys

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

// RekeyToPages moves rows keyed to these jobs back to their page's key, in the
// caller's transaction, unless the person already has a row on that page
// (theirs stays; the job row is then deleted with the job by the foreign key,
// or kept by the caller's rules). The lowest id wins among rows that would
// share a page key.
func RekeyToPages(ctx context.Context, jobIDs []string) error {
	if len(jobIDs) == 0 {
		return nil
	}
	keys := make([]string, len(jobIDs))
	for i, id := range jobIDs {
		keys[i] = "job:" + id
	}
	for _, t := range []string{"app.applications", "app.saved_jobs"} {
		_, err := db.Exec(ctx, fmt.Sprintf(`
			update %[1]s r set job_key = r.url_key
			where r.job_key in (?)
			  and not exists (select 1 from %[1]s o where o.user_id = r.user_id and o.job_key = r.url_key)
			  and not exists (select 1 from %[1]s o where o.user_id = r.user_id and o.url_key = r.url_key
			                    and o.job_key in (?) and o.id < r.id)`, t), db.In(keys), db.In(keys))
		if err != nil {
			return err
		}
	}
	return nil
}
