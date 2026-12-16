// Package counts is the one way to count what we watch: `crawl:stats` prints
// these, and the admin area shows them. Every session counts with the same words:
//
//	company       = an app.employers row (one per website, merged across ATSs)
//	watched board = an active crawl.feeds row (one company board on one ATS)
//	open jobs     = app.jobs with status 'open'
//
// Counted straight from the database, so every reader answers the same. The
// job counts read the whole open-job index: cache them in anything a person
// reloads (the admin area keeps them 5 minutes).
package counts

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/db"
)

// Companies counts companies, those with open jobs, and those new this week.
// "With open jobs" = one of its boards lists open jobs (feeds.open_jobs,
// recounted by the crawler in the transaction that changes them): the same
// set as asking app.jobs, in milliseconds instead of seconds.
type Companies struct {
	Total int64 `db:"total"`
	Open  int64 `db:"open"`
	Week  int64 `db:"week"`
}

func CountCompanies(ctx context.Context) (Companies, error) {
	return db.SelectOne[Companies](ctx, `
		select count(*) as total,
		  (select count(distinct employer_id) from crawl.feeds where open_jobs > 0) as open,
		  count(*) filter (where e.created_at > now() - interval '7 days') as week
		from app.employers e`)
}

// Boards counts boards by state.
type Boards struct {
	Total   int64 `db:"total"`
	Active  int64 `db:"active"`
	Open    int64 `db:"open"`
	Never   int64 `db:"never"`
	Failing int64 `db:"failing"`
	Due     int64 `db:"due"`
	Week    int64 `db:"week"`
}

func CountBoards(ctx context.Context) (Boards, error) {
	return db.SelectOne[Boards](ctx, `
		select count(*) as total,
		  count(*) filter (where status = 'active') as active,
		  count(*) filter (where open_jobs > 0) as open,
		  count(*) filter (where status = 'active' and last_checked_at is null) as never,
		  count(*) filter (where status = 'active' and failures > 0) as failing,
		  count(*) filter (where status = 'active' and next_check_at <= now()) as due,
		  count(*) filter (where created_at > now() - interval '7 days') as week
		from crawl.feeds`)
}

// Jobs counts open jobs, and jobs first stored (still open) or closed lately.
type Jobs struct {
	Open      int64 `db:"open"`
	Week      int64 `db:"week"`
	Day       int64 `db:"day"`
	ClosedDay int64 `db:"closed_day"`
}

func CountJobs(ctx context.Context) (Jobs, error) {
	return db.SelectOne[Jobs](ctx, `
		select
		  (select count(*) from app.jobs where status = 'open') as open,
		  (select count(*) from app.jobs where status = 'open' and first_seen_at > now() - interval '7 days') as week,
		  (select count(*) from app.jobs where status = 'open' and first_seen_at > now() - interval '1 day') as day,
		  (select count(*) from app.jobs where status = 'closed' and closed_at > now() - interval '1 day') as closed_day`)
}

// SourceBoards is one ATS's boards by status, and its open jobs.
type SourceBoards struct {
	Source     string `db:"source"`
	Active     int64  `db:"active"`
	Moved      int64  `db:"moved"`
	Dead       int64  `db:"dead"`
	Paused     int64  `db:"paused"`
	OpenBoards int64  `db:"open_boards"`
	Never      int64  `db:"never"`
	Total      int64  `db:"total"`
	OpenJobs   int64  `db:"open_jobs"`
}

// BoardsBySource is boards by ATS × status, with each ATS's open jobs
// (counted once in one join), most boards first.
func BoardsBySource(ctx context.Context) ([]SourceBoards, error) {
	return db.Select[SourceBoards](ctx, `
		with boards as (
		  select source,
		    count(*) filter (where status = 'active') as active,
		    count(*) filter (where status = 'moved') as moved,
		    count(*) filter (where status = 'dead') as dead,
		    count(*) filter (where status = 'paused') as paused,
		    count(*) filter (where open_jobs > 0) as open_boards,
		    count(*) filter (where status = 'active' and last_checked_at is null) as never,
		    count(*) as total
		  from crawl.feeds group by source
		), open as (
		  select f.source, count(*) as open_jobs
		  from app.jobs j join crawl.feeds f on f.id = j.feed_id
		  where j.status = 'open' group by f.source
		)
		select b.*, coalesce(o.open_jobs, 0) as open_jobs
		from boards b left join open o using (source) order by b.total desc`)
}

// SourceBacklog is one ATS's watched boards whose check is due: never read
// well yet (fresh) or known, and how long the oldest has waited.
type SourceBacklog struct {
	Source      string `db:"source"`
	Fresh       int64  `db:"fresh"`
	Known       int64  `db:"known"`
	OldestHours *int64 `db:"oldest_hours"`
}

func BacklogBySource(ctx context.Context) ([]SourceBacklog, error) {
	return db.Select[SourceBacklog](ctx, `
		select source,
		  count(*) filter (where last_ok_at is null) as fresh,
		  count(*) filter (where last_ok_at is not null) as known,
		  round(extract(epoch from now() - min(next_check_at)) / 3600)::bigint as oldest_hours
		from crawl.feeds where status = 'active' and next_check_at <= now()
		group by source order by count(*) desc`)
}

// ErrorKinds are the kinds a failed check stores first in last_error; older
// rows count as "other".
var ErrorKinds = []string{"not_found", "http_4xx", "http_5xx", "timeout", "shape", "busy", "other"}

// SourceFailing is how many watched boards of an ATS fail with one kind.
type SourceFailing struct {
	Source string `db:"source"`
	Kind   string `db:"kind"`
	Boards int64  `db:"boards"`
}

func FailingBySource(ctx context.Context) ([]SourceFailing, error) {
	return db.Select[SourceFailing](ctx, `
		select source,
		  case when split_part(last_error, ':', 1) in ('not_found', 'http_4xx', 'http_5xx', 'timeout', 'shape', 'busy')
		    then split_part(last_error, ':', 1) else 'other' end as kind,
		  count(*) as boards
		from crawl.feeds where status = 'active' and failures > 0
		group by 1, 2 order by 1, 3 desc`)
}

// EmptiedBoard is a board where more than half its open jobs closed in the
// last day: they may really have closed them, or be misread.
type EmptiedBoard struct {
	FeedID     uuid.UUID  `db:"id" json:"feedId"`
	Source     string     `db:"source" json:"source"`
	Slug       string     `db:"slug" json:"slug"`
	EmployerID *uuid.UUID `db:"employer_id" json:"employerId"`
	Closed     int64      `db:"closed" json:"closed"`
	Open       int64      `db:"open" json:"open"`
}

func EmptiedBoards(ctx context.Context) ([]EmptiedBoard, error) {
	return db.Select[EmptiedBoard](ctx, `
		select f.id, f.source, f.slug, f.employer_id, c.closed, f.open_jobs as open
		from (select feed_id, count(*) as closed from app.jobs
		      where status = 'closed' and closed_at > now() - interval '1 day' group by feed_id) c
		join crawl.feeds f on f.id = c.feed_id
		where c.closed > f.open_jobs
		order by c.closed desc`)
}

// WayBoards is the boards one way of finding companies brought in.
type WayBoards struct {
	FoundVia string `db:"found_via"`
	Total    int64  `db:"total"`
	Active   int64  `db:"active"`
	Open     int64  `db:"open"`
	Week     int64  `db:"week"`
}

func BoardsByWay(ctx context.Context) ([]WayBoards, error) {
	return db.Select[WayBoards](ctx, `
		select found_via, count(*) as total,
		  count(*) filter (where status = 'active') as active,
		  count(*) filter (where open_jobs > 0) as open,
		  count(*) filter (where created_at > now() - interval '7 days') as week
		from crawl.feeds group by found_via order by count(*) desc`)
}

// Sites counts the company websites the careers-page finder looked at.
type Sites struct {
	Total      int64 `db:"total"`
	WithBoards int64 `db:"with_boards"`
	Failed     int64 `db:"failed"`
}

func CountSites(ctx context.Context) (Sites, error) {
	return db.SelectOne[Sites](ctx, `
		select count(*) as total,
		  count(*) filter (where cardinality(found) > 0) as with_boards,
		  count(*) filter (where error is not null and cardinality(found) = 0) as failed
		from crawl.sites`)
}

// DiscoveryJob is one scheduled discovery job's last run and its next.
type DiscoveryJob struct {
	Job           string     `db:"job" json:"job"`
	LastStartedAt *time.Time `db:"last_started_at" json:"lastStartedAt"`
	// Minutes is nil while it runs, or when the run was cut off.
	Minutes    *int64    `db:"minutes" json:"minutes"`
	LastFound  *int64    `db:"last_found" json:"lastFound"`
	LastNew    *int64    `db:"last_new" json:"lastNew"`
	LastError  *string   `db:"last_error" json:"lastError"`
	Note       *string   `db:"note" json:"note"`
	WaitingFor *string   `db:"waiting_for" json:"waitingFor"`
	Failures   int64     `db:"failures" json:"failures"`
	NextRunAt  time.Time `db:"next_run_at" json:"nextRunAt"`
}

func DiscoveryJobs(ctx context.Context) ([]DiscoveryJob, error) {
	return db.Select[DiscoveryJob](ctx, `
		select job, last_started_at, last_found::bigint, last_new::bigint, last_error, note, waiting_for,
		  failures::bigint, next_run_at,
		  case when last_finished_at >= last_started_at
		    then round(extract(epoch from (last_finished_at - last_started_at)) / 60)::bigint end as minutes
		from crawl.discover_state order by job`)
}

// DetailFields are the company details the enricher fills, each counted over
// all companies (DetailsFilled), in the order people read them.
var DetailFields = []string{
	"website", "logo", "description", "industry", "kind", "size_stated", "size_estimated",
	"employees", "founded", "links", "linkedin", "address", "country", "focus", "pay",
	"facts_at", "homepage_tried", "homepage_read", "industry_asked",
}

// DetailsFilled is how many companies have each detail filled, plus "total".
func DetailsFilled(ctx context.Context) (map[string]int64, error) {
	type row struct {
		Total         int64 `db:"total"`
		Website       int64 `db:"website"`
		Logo          int64 `db:"logo"`
		Description   int64 `db:"description"`
		Industry      int64 `db:"industry"`
		Kind          int64 `db:"kind"`
		SizeStated    int64 `db:"size_stated"`
		SizeEstimated int64 `db:"size_estimated"`
		Employees     int64 `db:"employees"`
		Founded       int64 `db:"founded"`
		Links         int64 `db:"links"`
		LinkedIn      int64 `db:"linkedin"`
		Address       int64 `db:"address"`
		Country       int64 `db:"country"`
		Focus         int64 `db:"focus"`
		Pay           int64 `db:"pay"`
		FactsAt       int64 `db:"facts_at"`
		HomepageTried int64 `db:"homepage_tried"`
		HomepageRead  int64 `db:"homepage_read"`
		IndustryAsked int64 `db:"industry_asked"`
	}
	r, err := db.SelectOne[row](ctx, `
		select count(*) as total,
		  count(*) filter (where website is not null) as website,
		  count(*) filter (where logo_url is not null) as logo,
		  count(*) filter (where description is not null) as description,
		  count(*) filter (where industry is not null) as industry,
		  count(*) filter (where kind <> 'unknown') as kind,
		  count(*) filter (where size_source = 'stated') as size_stated,
		  count(*) filter (where size_source = 'estimated') as size_estimated,
		  count(*) filter (where employee_count is not null) as employees,
		  count(*) filter (where founded_year is not null) as founded,
		  count(*) filter (where links <> '{}'::jsonb) as links,
		  count(*) filter (where links->'linkedin' is not null) as linkedin,
		  count(*) filter (where address is not null) as address,
		  count(*) filter (where coalesce(address->>'addressCountry', hq_country) is not null) as country,
		  count(*) filter (where cardinality(focus_categories) > 0) as focus,
		  count(*) filter (where pay_currency is not null) as pay,
		  count(*) filter (where facts_at is not null) as facts_at,
		  count(*) filter (where homepage_read_at is not null) as homepage_tried,
		  count(*) filter (where homepage_read_at is not null and homepage_error is null) as homepage_read,
		  count(*) filter (where industry_key is not null) as industry_asked
		from app.employers`)
	if err != nil {
		return nil, err
	}
	return map[string]int64{
		"total": r.Total, "website": r.Website, "logo": r.Logo, "description": r.Description,
		"industry": r.Industry, "kind": r.Kind, "size_stated": r.SizeStated, "size_estimated": r.SizeEstimated,
		"employees": r.Employees, "founded": r.Founded, "links": r.Links, "linkedin": r.LinkedIn,
		"address": r.Address, "country": r.Country, "focus": r.Focus, "pay": r.Pay, "facts_at": r.FactsAt,
		"homepage_tried": r.HomepageTried, "homepage_read": r.HomepageRead, "industry_asked": r.IndustryAsked,
	}, nil
}
