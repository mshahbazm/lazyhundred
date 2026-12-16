package counts

import (
	"context"
	"math"

	"go.laravel.com/db"
)

// The truth audit's headline, per ATS from its latest finished run that
// audited it: the share of sampled open jobs that their ATS still lists, whose
// links work, and whose checked fields are neither wrong nor missing. Every
// sampled job counts, unreachable ones too (a job we couldn't verify isn't a
// verified job), with a Wilson 95% interval. It measures the jobs we hold,
// not how many of the world's jobs we hold.

// valueFields is how many value fields the audit compares per listed job
// (title, country, workplace, pay: crawl/audit's VALUE_FIELDS).
const valueFields = 4

// AtsAccuracy is one ATS's open sample in its latest audit.
type AtsAccuracy struct {
	Source      string `db:"source"`
	Day         string `db:"day"`
	Sampled     int64  `db:"sampled"`
	Boards      int64  `db:"boards"`
	OK          int64  `db:"ok"`
	Stale       int64  `db:"stale"`
	Wrong       int64  `db:"wrong"`
	Missing     int64  `db:"missing"`
	Unreachable int64  `db:"unreachable"`
	// FieldsChecked of FieldsPossible value fields on listed jobs had an
	// independent reference.
	FieldsChecked  int64 `db:"fields_checked"`
	FieldsPossible int64 `db:"fields_possible"`
}

// CI is the Wilson 95% interval of OK of Sampled.
func (a AtsAccuracy) CI() (low, high float64) { return Wilson(a.OK, a.Sampled) }

// AccuracyByAts is each audited ATS's open sample, by ATS name.
func AccuracyByAts(ctx context.Context) ([]AtsAccuracy, error) {
	return db.Select[AtsAccuracy](ctx, `
		with last as (
		  select distinct on (r.source) r.source, r.run_id, u.day
		  from crawl.audit_results r join crawl.audit_runs u on u.id = r.run_id
		  where u.finished_at is not null
		  order by r.source, u.started_at desc
		)
		select r.source, l.day::text as day,
		  count(*) as sampled,
		  count(distinct r.feed_id) as boards,
		  count(*) filter (where r.verdict = 'ok') as ok,
		  count(*) filter (where r.verdict = 'gone_but_open_here') as stale,
		  count(*) filter (where r.verdict = 'field_mismatch') as wrong,
		  count(*) filter (where r.verdict = 'field_missing') as missing,
		  count(*) filter (where r.verdict = 'unreachable') as unreachable,
		  coalesce(sum((select count(*) from jsonb_object_keys(coalesce(r.detail->'checks', '{}'::jsonb))))
		    filter (where r.detail->>'ats' = 'listed'), 0)::bigint as fields_checked,
		  (count(*) filter (where r.detail->>'ats' = 'listed')) * ? as fields_possible
		from crawl.audit_results r join last l on l.source = r.source and l.run_id = r.run_id
		where r.sample = 'open'
		group by r.source, l.day
		order by r.source`, valueFields)
}

// Overall is live and correct over all our open jobs.
type Overall struct {
	P, Low, High float64
	// Covered is the share of our open jobs the audited ATSs hold.
	Covered float64
}

// WeightedAccuracy weights each ATS's share by its open jobs today (a
// stratified estimate), with a 95% interval; false when nothing is audited.
func WeightedAccuracy(perAts []AtsAccuracy, openJobs map[string]int64) (Overall, bool) {
	var covered, estimate, variance float64
	for _, a := range perAts {
		w := float64(openJobs[a.Source])
		if a.Sampled == 0 || w == 0 {
			continue
		}
		// Agresti–Coull for the variance, so a stratum at 0% or 100% still has some.
		pAdj := float64(a.OK+2) / float64(a.Sampled+4)
		covered += w
		estimate += w * float64(a.OK) / float64(a.Sampled)
		variance += w * w * (pAdj * (1 - pAdj) / float64(a.Sampled+4))
	}
	if covered == 0 {
		return Overall{}, false
	}
	p := estimate / covered
	half := 1.96 * math.Sqrt(variance) / covered
	var all float64
	for _, n := range openJobs {
		all += float64(n)
	}
	out := Overall{P: p, Low: math.Max(0, p-half), High: math.Min(1, p+half)}
	if all > 0 {
		out.Covered = covered / all
	}
	return out, true
}

// Wilson is the Wilson score 95% interval of k successes in n.
func Wilson(k, n int64) (low, high float64) {
	if n == 0 {
		return 0, 1
	}
	const z = 1.96
	p := float64(k) / float64(n)
	nf := float64(n)
	d := 1 + z*z/nf
	mid := (p + z*z/(2*nf)) / d
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / d
	return math.Max(0, mid-half), math.Min(1, mid+half)
}
