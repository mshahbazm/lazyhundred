package directory

import (
	"context"
	"time"
	"uuid"
)

// SitemapJob contains just what a public job link needs.
type SitemapJob struct {
	ID       uuid.UUID `db:"id"`
	Title    string    `db:"title"`
	Employer string    `db:"employer_name"`
	Changed  time.Time `db:"changed"`
}

// SitemapJobs selects recent public postings with employer hiring data
// beyond the original ad. Bound the candidates before checking freshness:
// even during a crawler outage we shouldn't scan the whole directory.
func SitemapJobs(ctx context.Context, now time.Time) ([]SitemapJob, error) {
	const maxCandidates = 5000
	type candidate struct {
		SitemapJob
		Fingerprint string `db:"fingerprint"`
		Confirmed   bool   `db:"confirmed"`
	}
	// An unchanged job isn't rewritten on every check. The board's last
	// successful read confirms it only if the job hasn't missed a check.
	jobs := mainT.from().SelectRaw(`j.id, j.title, `+employerName+` as employer_name,
		greatest(j.updated_at, j.reopened_at) as changed, j.fingerprint,
		(f.status = 'active' and f.last_ok_at is not null and f.last_ok_at >= ? and j.missed_checks = 0) as confirmed`, now.Add(-day)).
		WhereRaw("j.status = 'open' and j.fingerprint is not null and btrim(j.title) <> '' and btrim(j.description) <> ''").
		WhereRaw("e.open_jobs > 1 and e.kind <> 'marketplace' and (e.remote_percent is not null or e.pay_min is not null)").
		WhereRaw("(j.valid_through is null or j.valid_through > ?)", now)
	rows, err := where(jobs, mainT.visible(GuestReader(now))).
		OrderByRaw(mainT.postedAt() + " desc, j.id desc").Limit(maxCandidates).Get[candidate](ctx)
	if err != nil {
		return nil, err
	}
	// The board's fingerprint groups similar vacancies, including some
	// different cities. Use it for selection only, never for redirects.
	seen := make(map[string]bool, len(rows))
	out := make([]SitemapJob, 0, len(rows))
	for _, row := range rows {
		if row.Confirmed && !seen[row.Fingerprint] {
			out = append(out, row.SitemapJob)
			seen[row.Fingerprint] = true
		}
	}
	return out, nil
}
