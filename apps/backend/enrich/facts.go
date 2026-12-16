package enrich

// Facts worked out from a company's open jobs, in SQL: open jobs, new in the
// last 30 days, share remote, share that repeat another (duplicate_percent:
// the same title in the same country, jobs.fingerprint: one job on several
// boards, or many near-identical postings), the roles it mostly hires for,
// its typical pay, the ATSs its watched boards are on, and an estimated size
// band when the company states none. Cheap: one statement per batch. An
// employer is due when it has never been counted, when one of its boards
// changed since (crawl.feeds.last_changed_at: jobs added or closed), or daily
// (so "new in 30 days" ages and merges are caught). Also drops a logo URL we
// wouldn't show (not https, a tracking pixel), and sets the industry its ATS
// states until the model answers (stated_industry.go).

import (
	"context"
	"fmt"

	"go.laravel.com/db"
)

const (
	// FactsBatch is how many employers one statement counts.
	FactsBatch = 500
	// focusShare: a category counts as a focus with at least this share of the
	// jobs with a known role (`other` aside); the top one always does.
	focusShare = 0.25
	maxFocus   = 3
)

// factsDue is the due condition, on `e` (app.employers).
const factsDue = `(e.facts_at is null
  or e.facts_at < now() - interval '1 day'
  or exists (select 1 from crawl.feeds f where f.employer_id = e.id and f.last_changed_at > e.facts_at))`

// CountFactsDue is how many employers' facts are due.
func CountFactsDue(ctx context.Context) (int, error) {
	return db.SelectOne[int](ctx, "select count(*)::int from app.employers e where "+factsDue)
}

var refreshFactsSQL = fmt.Sprintf(`
    with batch as (
      select e.id from app.employers e
      where %[1]s
      order by e.facts_at nulls first, e.id
      limit ?
    ),
    -- Each employer: its open jobs, looked up by its index (jobs_employer_idx). As a plain join the
    -- planner may scan every job instead (500 employers can look like most of the table);
    -- offset 0 keeps the subquery from being flattened into one.
    open as (
      select b.id as employer_id, j.category, j.workplace_type, j.first_seen_at,
        j.salary_min, j.salary_max, j.salary_currency, j.salary_unit, j.fingerprint
      from batch b cross join lateral (
        select j.category, j.workplace_type, j.first_seen_at, j.salary_min, j.salary_max, j.salary_currency, j.salary_unit, j.fingerprint
        from app.jobs j where j.employer_id = b.id and j.status = 'open'
        offset 0
      ) j
    ),
    counts as (
      select employer_id, count(*)::int as open_jobs,
        count(*) filter (where first_seen_at > now() - interval '30 days')::int as new_30d,
        round(100.0 * count(*) filter (where workplace_type = 'REMOTE') / count(*))::int as remote_percent
      from open group by employer_id
    ),
    -- Open jobs whose fingerprint another of its open jobs shares.
    repeats as (
      select employer_id, sum(n)::int as repeated
      from (select employer_id, fingerprint, count(*) as n from open where fingerprint is not null group by 1, 2) f
      where n > 1 group by employer_id
    ),
    roles as (
      select employer_id, category, count(*) as n, sum(count(*)) over (partition by employer_id) as total,
        -- Ties go to the category name, so the same jobs always give the same order (the top
        -- category is part of the key of the industry call, industry.go).
        row_number() over (partition by employer_id order by count(*) desc, category asc) as rank
      from open where category is not null and category <> 'other'
      group by employer_id, category
    ),
    focus as (
      select employer_id, array_agg(category order by rank) as categories
      from roles where rank <= %[2]d and (rank = 1 or n >= %[3]v * total)
      group by employer_id
    ),
    -- Pay in the currency and unit most of its paid jobs use, then the medians there.
    pay_kind as (
      select distinct on (employer_id) employer_id, salary_currency, salary_unit
      from open
      where salary_currency is not null and salary_unit is not null and coalesce(salary_min, salary_max) is not null
      group by employer_id, salary_currency, salary_unit
      order by employer_id, count(*) desc, salary_currency, salary_unit
    ),
    pay as (
      select k.employer_id, k.salary_currency as currency, k.salary_unit as unit,
        percentile_cont(0.5) within group (order by coalesce(o.salary_min, o.salary_max)) as min,
        percentile_cont(0.5) within group (order by coalesce(o.salary_max, o.salary_min)) as max
      from pay_kind k join open o on o.employer_id = k.employer_id
        and o.salary_currency = k.salary_currency and o.salary_unit = k.salary_unit
      where coalesce(o.salary_min, o.salary_max) is not null
      group by k.employer_id, k.salary_currency, k.salary_unit
    ),
    ats as (
      select f.employer_id, array_agg(distinct f.source order by f.source) as sources
      from crawl.feeds f join batch b on b.id = f.employer_id
      where f.status = 'active'
      group by f.employer_id
    )
    update app.employers e set
      open_jobs = coalesce(c.open_jobs, 0),
      new_jobs_30d = coalesce(c.new_30d, 0),
      remote_percent = c.remote_percent,
      duplicate_percent = case when c.open_jobs > 0 then round(100.0 * coalesce(r.repeated, 0) / c.open_jobs)::int end,
      focus_categories = coalesce(fo.categories, '{}'),
      pay_min = round(p.min::numeric, 2),
      pay_max = round(p.max::numeric, 2),
      pay_currency = p.currency,
      pay_unit = p.unit,
      ats_sources = coalesce(a.sources, '{}'),
      -- A stated size stays; an estimate follows the jobs. Jobs at agencies, staffing firms
      -- and marketplaces are for their clients, so they say nothing about their own size.
      size = case
        when e.size_source = 'stated' then e.size
        when e.kind in ('agency', 'staffing', 'marketplace') then null
        else %[4]s end,
      size_source = case
        when e.size_source = 'stated' then 'stated'
        when e.kind in ('agency', 'staffing', 'marketplace') or coalesce(c.open_jobs, 0) = 0 then null
        else 'estimated' end,
      -- A logo the crawler took from the ATS (set when the employer was made).
      logo_source = case when e.logo_url is null then null else coalesce(e.logo_source, 'ats') end,
      facts_at = now()
    from batch b
      left join counts c on c.employer_id = b.id
      left join repeats r on r.employer_id = b.id
      left join focus fo on fo.employer_id = b.id
      left join pay p on p.employer_id = b.id
      left join ats a on a.employer_id = b.id
    where e.id = b.id
    returning e.id::text as id, e.logo_url`, factsDue, maxFocus, focusShare, estimatedBandSQL("coalesce(c.open_jobs, 0)"))

// RefreshFacts recounts one batch of due employers; how many (0 = none due).
func RefreshFacts(ctx context.Context, batch int) (int, error) {
	type counted struct {
		ID      string  `db:"id"`
		LogoURL *string `db:"logo_url"`
	}
	updated, err := db.Select[counted](ctx, refreshFactsSQL, batch)
	if err != nil {
		return 0, fmt.Errorf("facts: %w", err)
	}
	ids := make([]string, len(updated))
	for i, r := range updated {
		ids[i] = r.ID
		// Logos we wouldn't show go, so the homepage's can take their place.
		if r.LogoURL != nil && goodImageURL(*r.LogoURL) == "" {
			if _, err := db.Exec(ctx, "update app.employers set logo_url = null, logo_source = null where id = ?::uuid and logo_url = ?", r.ID, *r.LogoURL); err != nil {
				return 0, fmt.Errorf("facts: drop logo: %w", err)
			}
		}
	}
	// The industry its ATS states, until the model answers.
	if _, err := refreshStatedIndustry(ctx, ids); err != nil {
		return 0, err
	}
	return len(updated), nil
}
