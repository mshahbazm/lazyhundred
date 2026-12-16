// Package months writes a summary of each company's month
// (app.employer_months), kept for good: closed jobs are deleted
// CRAWL_DELETE_CLOSED_AFTER_DAYS after closing, the month they were opened and
// closed in stays. What each count means (opened = first stored that month
// and not backlog; backlog = already on its board when we started watching
// it; closed; open at month end; median days open of the jobs closed that
// month, from least(date_posted, first_seen_at)) is in CLAUDE.md →
// "Company months".
//
// Order with the deletion, made explicit: a month is built once it is over
// (UTC), in order, and recorded in crawl.month_builds; the store's deletion of
// closed jobs only takes jobs closed in a built month (DeletableBefore). So a
// month's closed jobs can't go before its summary is written, whatever the
// retention or however long the crawler was down. Shard 0's hourly cleanup
// builds the months that are due (BuildDue) just before it deletes.
//
// Per month, for every employer with a job that existed in it (first stored
// before its end, not closed before its start): one SQL statement per batch
// employers, each employer's jobs read by jobs_employer_idx. A rerun
// overwrites (upsert) and removes rows of employers with no job left in the
// month (a merge or split moved them). An employer merged away mid-build fails
// its batch (the foreign key): the cleanup logs it and the month is built
// again the next hour, nothing deleted meanwhile. Rebuilding a month is honest
// only while every job closed since its start is still held: `crawl:months
// --month YYYY-MM` refuses a month that ended more than
// CRAWL_DELETE_CLOSED_AFTER_DAYS ago.
package months

import (
	"context"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/company"
)

const batch = 500

// MonthOf is "YYYY-MM-01", the UTC month t is in.
func MonthOf(t time.Time) string { return t.UTC().Format("2006-01") + "-01" }

// StartAt is the start of month ("YYYY-MM-01") in UTC.
func StartAt(month string) time.Time {
	t, _ := time.Parse(time.DateOnly, month)
	return t
}

// Next is the month after month ("YYYY-MM-01").
func Next(month string) string { return MonthOf(StartAt(month).AddDate(0, 1, 0)) }

// LastBuiltMonth is the last month built (crawl.month_builds); "" when none is.
func LastBuiltMonth(ctx context.Context) (string, error) {
	return db.SelectOne[string](ctx, `select coalesce(max(month)::text, '') from crawl.month_builds`)
}

// DeletableBefore is the moment before which closed jobs may be deleted: the
// end of the last built month. ok is false when none is built yet: then
// nothing may be deleted.
func DeletableBefore(ctx context.Context) (before time.Time, ok bool, err error) {
	last, err := LastBuiltMonth(ctx)
	if err != nil || last == "" {
		return time.Time{}, false, err
	}
	return StartAt(Next(last)), true, nil
}

// BuildDue builds every month that is over and not built yet, oldest first:
// from the month after the last built, or, the first time, the month of the
// earliest board. It returns the months built ("YYYY-MM-01" each).
func BuildDue(ctx context.Context, now time.Time) ([]string, error) {
	current := MonthOf(now)
	month, err := LastBuiltMonth(ctx)
	if err != nil {
		return nil, err
	}
	if month != "" {
		month = Next(month)
	} else if month, err = firstMonth(ctx); err != nil {
		return nil, err
	}
	var built []string
	for ; month != "" && month < current; month = Next(month) {
		if _, err := BuildMonth(ctx, month); err != nil {
			return built, err
		}
		built = append(built, month)
	}
	return built, nil
}

// firstMonth is the first month to build: that of the earliest board
// (crawl.feeds, small), which no job predates (a job is stored by a check of
// its board). Read hourly until the first build, so never a pass over
// app.jobs; months before any job are built empty. "" when there is no board.
func firstMonth(ctx context.Context) (string, error) {
	return db.SelectOne[string](ctx, `select coalesce(to_char(min(created_at) at time zone 'UTC', 'YYYY-MM-01'), '') from crawl.feeds`)
}

// BuildMonth (re)writes one month's rows for every employer, then records the
// month built. It returns the rows written.
func BuildMonth(ctx context.Context, month string) (int, error) {
	written := 0
	after := "00000000-0000-0000-0000-000000000000"
	for {
		ids, err := db.Select[string](ctx, `select id::text from app.employers where id > ?::uuid order by id limit ?`, after, batch)
		if err != nil {
			return written, err
		}
		if len(ids) == 0 {
			break
		}
		after = ids[len(ids)-1]
		n, err := buildBatch(ctx, month, ids)
		if err != nil {
			return written, err
		}
		written += n
		if len(ids) < batch {
			break
		}
	}
	_, err := db.Exec(ctx, `
		insert into crawl.month_builds (month, employers, built_at) values (?::date, ?, now())
		on conflict (month) do update set employers = excluded.employers, built_at = now()`, month, written)
	return written, err
}

// buildBatch is one month for a batch of employers: one statement. (No
// apostrophes in its SQL comments: the ? placeholders are rewritten outside
// quotes, and a lone one would read as a string to the end.)
func buildBatch(ctx context.Context, month string, employerIDs []string) (int, error) {
	start := StartAt(month).Format(time.RFC3339)
	end := StartAt(Next(month)).Format(time.RFC3339)
	rows, err := db.Select[string](ctx, `
		with batch as (select unnest(?::uuid[]) as id),
		-- The jobs of each employer that existed in the month, by the employer index (jobs_employer_idx); offset 0
		-- keeps the planner from flattening it into a scan of every job (as in enrich/facts.ts).
		held as (
			select b.id as employer_id, j.*
			from batch b cross join lateral (
				select j.feed_id, j.first_seen_at, j.pre_existing, j.date_posted, j.closed_at, j.category, j.seniority,
					j.workplace_type, j.locations, j.salary_min, j.salary_max, j.salary_currency, j.salary_unit
				from app.jobs j
				where j.employer_id = b.id and j.first_seen_at < ?::timestamptz
					and (j.closed_at is null or j.closed_at >= ?::timestamptz)
				offset 0
			) j
		),
		-- backlog: already on the board when we started watching it. A row stored before
		-- pre_existing was recorded (null) is backlog when it is the earliest sighting on its board
		-- among these jobs (a board's first read lists what was already there).
		marked as (
			select h.*, coalesce(h.pre_existing, h.first_seen_at = min(h.first_seen_at) over (partition by h.feed_id)) as backlog
			from held h
		),
		-- started: when it was first open, where we know it: the earlier of its posting date and our
		-- first sighting, else our first sighting unless it is backlog (posted any time before).
		jobs as (
			select m.*,
				case when m.date_posted is not null then least(m.date_posted, m.first_seen_at)
					when not m.backlog then m.first_seen_at end as started,
				m.first_seen_at >= ?::timestamptz and not m.backlog as opened,
				m.first_seen_at >= ?::timestamptz and m.backlog as backlog_in,
				coalesce(m.closed_at < ?::timestamptz, false) as closed_in,
				coalesce(m.closed_at >= ?::timestamptz, true) as open_end
			from marked m
		),
		counts as (
			select employer_id,
				count(*) filter (where opened)::int as opened,
				count(*) filter (where backlog_in)::int as backlog,
				count(*) filter (where closed_in)::int as closed,
				count(*) filter (where open_end)::int as open_at_end,
				percentile_cont(0.5) within group (order by extract(epoch from closed_at - started) / 86400)
					filter (where closed_in and started is not null) as median_days,
				count(*) filter (where closed_in and started is not null)::int as days_jobs
			from jobs group by employer_id
		),
		-- The two sets broken down: 'opened' (new this month) and 'open' (open at month end).
		member as (
			select j.*, s.name as set
			from jobs j cross join lateral (values ('opened', j.opened), ('open', j.open_end)) s(name, member)
			where s.member
		),
		keyed as (
			select m.employer_id, m.set, d.dim, d.key, count(*) as n
			from member m cross join lateral (
				select 'category', m.category union all
				select 'seniority', m.seniority union all
				select 'workplace', m.workplace_type union all
				select distinct 'country', c from unnest(app.job_countries(m.locations)) c
			) d(dim, key)
			where d.key is not null
			group by 1, 2, 3, 4
		),
		dims as (
			select employer_id, set, dim, jsonb_object_agg(key, n) as obj from keyed group by 1, 2, 3
		),
		paid as (
			select employer_id, set, salary_currency || '/' || salary_unit as kind, jsonb_build_object(
				'min', round(percentile_cont(0.5) within group (order by coalesce(salary_min, salary_max))::numeric, 2),
				'max', round(percentile_cont(0.5) within group (order by coalesce(salary_max, salary_min))::numeric, 2),
				'jobs', count(*)) as obj
			from member
			where salary_currency is not null and salary_unit is not null and coalesce(salary_min, salary_max) is not null
			group by 1, 2, 3
		),
		parts as (
			select employer_id, set, dim, obj from dims
			union all
			select employer_id, set, 'pay', jsonb_object_agg(kind, obj) from paid group by 1, 2
		),
		sets as (
			select employer_id,
				coalesce(jsonb_object_agg(dim, obj) filter (where set = 'opened'), '{}') as opened_by,
				coalesce(jsonb_object_agg(dim, obj) filter (where set = 'open'), '{}') as open_by
			from parts group by employer_id
		),
		-- Employers of the batch with no job left in the month (moved by a merge or split since).
		gone as (
			delete from app.employer_months em using batch b
			where em.employer_id = b.id and em.month = ?::date
				and not exists (select 1 from counts c where c.employer_id = b.id)
		)
		insert into app.employer_months as em (employer_id, month, opened, backlog, closed, open_at_end,
			median_days_open, days_open_jobs, opened_by, open_by, built_at)
		select c.employer_id, ?::date, c.opened, c.backlog, c.closed, c.open_at_end,
			round(c.median_days::numeric, 1), c.days_jobs, coalesce(s.opened_by, '{}'), coalesce(s.open_by, '{}'), now()
		from counts c left join sets s on s.employer_id = c.employer_id
		on conflict (employer_id, month) do update set
			opened = excluded.opened, backlog = excluded.backlog, closed = excluded.closed,
			open_at_end = excluded.open_at_end, median_days_open = excluded.median_days_open,
			days_open_jobs = excluded.days_open_jobs, opened_by = excluded.opened_by, open_by = excluded.open_by,
			built_at = excluded.built_at
		returning em.employer_id::text`,
		"{"+strings.Join(employerIDs, ",")+"}", end, start, start, start, end, end, month, month)
	return len(rows), err
}

// monthRow is the part of an app.employer_months row a merge folds.
type monthRow struct {
	Month          string                          `db:"month"`
	Opened         int                             `db:"opened"`
	Backlog        int                             `db:"backlog"`
	Closed         int                             `db:"closed"`
	OpenAtEnd      int                             `db:"open_at_end"`
	MedianDaysOpen *string                         `db:"median_days_open"` // numeric as text, written back as read
	DaysOpenJobs   int                             `db:"days_open_jobs"`
	OpenedBy       db.JSON[company.MonthBreakdown] `db:"opened_by"`
	OpenBy         db.JSON[company.MonthBreakdown] `db:"open_by"`
}

const monthColumns = `month::text, opened, backlog, closed, open_at_end, median_days_open::text, days_open_jobs, opened_by, open_by`

// Fold folds employer fromID's months into intoID's, in the caller's
// transaction (a merge). Counts add up; a median can't be combined, so the one
// over more jobs is kept (median days open with its job count, and each pay
// "<currency>/<unit>"). A later rebuild of a month still held recounts it from
// the jobs.
func Fold(ctx context.Context, fromID, intoID string) error {
	moving, err := db.Select[monthRow](ctx, `select `+monthColumns+` from app.employer_months where employer_id = ?::uuid`, fromID)
	if err != nil || len(moving) == 0 {
		return err
	}
	months := make([]string, len(moving))
	for i, m := range moving {
		months[i] = m.Month
	}
	kept, err := db.Select[monthRow](ctx, `select `+monthColumns+` from app.employer_months
		where employer_id = ?::uuid and month::text in (?)`, intoID, db.In(months))
	if err != nil {
		return err
	}
	keptBy := make(map[string]monthRow, len(kept))
	for _, k := range kept {
		keptBy[k.Month] = k
	}
	for _, m := range moving {
		row := m
		if k, ok := keptBy[m.Month]; ok {
			days := m
			if m.DaysOpenJobs <= k.DaysOpenJobs {
				days = k
			}
			row = monthRow{
				Month:          m.Month,
				Opened:         m.Opened + k.Opened,
				Backlog:        m.Backlog + k.Backlog,
				Closed:         m.Closed + k.Closed,
				OpenAtEnd:      m.OpenAtEnd + k.OpenAtEnd,
				MedianDaysOpen: days.MedianDaysOpen,
				DaysOpenJobs:   days.DaysOpenJobs,
				OpenedBy:       db.JSON[company.MonthBreakdown]{V: addBreakdowns(m.OpenedBy.V, k.OpenedBy.V)},
				OpenBy:         db.JSON[company.MonthBreakdown]{V: addBreakdowns(m.OpenBy.V, k.OpenBy.V)},
			}
		}
		// built_at is left as it was: a fold is no build.
		if _, err := db.Exec(ctx, `
			insert into app.employer_months (employer_id, month, opened, backlog, closed, open_at_end,
				median_days_open, days_open_jobs, opened_by, open_by)
			values (?::uuid, ?::date, ?, ?, ?, ?, ?::numeric, ?, ?::jsonb, ?::jsonb)
			on conflict (employer_id, month) do update set
				opened = excluded.opened, backlog = excluded.backlog, closed = excluded.closed,
				open_at_end = excluded.open_at_end, median_days_open = excluded.median_days_open,
				days_open_jobs = excluded.days_open_jobs, opened_by = excluded.opened_by, open_by = excluded.open_by`,
			intoID, row.Month, row.Opened, row.Backlog, row.Closed, row.OpenAtEnd,
			row.MedianDaysOpen, row.DaysOpenJobs, row.OpenedBy, row.OpenBy); err != nil {
			return err
		}
	}
	_, err = db.Exec(ctx, `delete from app.employer_months where employer_id = ?::uuid`, fromID)
	return err
}

// addBreakdowns adds b's counts to a's; pay keeps, per "<currency>/<unit>",
// the median over more jobs.
func addBreakdowns(a, b company.MonthBreakdown) company.MonthBreakdown {
	return company.MonthBreakdown{
		Category:  addCounts(a.Category, b.Category),
		Seniority: addCounts(a.Seniority, b.Seniority),
		Workplace: addCounts(a.Workplace, b.Workplace),
		Country:   addCounts(a.Country, b.Country),
		Pay:       morePaid(a.Pay, b.Pay),
	}
}

func addCounts(a, b map[string]int) map[string]int {
	if len(a)+len(b) == 0 {
		return nil
	}
	sum := make(map[string]int, len(a)+len(b))
	for k, n := range a {
		sum[k] += n
	}
	for k, n := range b {
		sum[k] += n
	}
	return sum
}

func morePaid(a, b map[string]company.MonthPay) map[string]company.MonthPay {
	if len(a)+len(b) == 0 {
		return nil
	}
	pay := make(map[string]company.MonthPay, len(a)+len(b))
	for k, p := range a {
		pay[k] = p
	}
	for k, p := range b {
		if q, ok := pay[k]; !ok || p.Jobs > q.Jobs {
			pay[k] = p
		}
	}
	return pay
}
