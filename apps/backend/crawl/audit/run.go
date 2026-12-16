package audit

// One truth audit: a random sample of jobs per ATS (each ATS its own stratum,
// so small ones are covered as well as big ones; within an ATS every open job
// has the same chance, so a plain share is an honest estimate over its open
// jobs), checked against the live source (check.go). A run is a
// crawl.audit_runs row, finished when every board it got to is stored; its
// jobs are crawl.audit_results rows.
//
// Cost: one list read per sampled board (ids only; none for an ATS whose job
// record decides, raw.go), one page per job, one more for an apply link on
// another page, one for an ATS read raw (raw.go). Capped by
// AUDIT_MAX_REQUESTS, checked before every request, each ATS held to its
// share of it (see Run); the board an ATS stops in, and its ones after,
// aren't stored or counted. A board that fails is its jobs' unreachable; a
// run that fails (the database) stops every worker before it gives up, and
// stays unfinished. Each ATS is worked one board at a time, the cheapest ATSs
// first, so the audit adds at most one board read per ATS to what the crawler
// has in flight.

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.laravel.com/db"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/logline"
	"app/pg"
)

// Summary is what one run came to. Cut: some ATS spent its share of the cap, so its boards left weren't checked.
type Summary struct {
	RunID    string
	Day      string
	Jobs     int
	Checked  int
	Requests int
	Cut      bool
}

// Day is today's UTC day.
func Day(now time.Time) string { return now.UTC().Format(time.DateOnly) }

// AuditedToday says whether today has a finished full audit (one that died part way doesn't count: the day runs again).
func AuditedToday(ctx context.Context, now time.Time) (bool, error) {
	ids, err := db.Select[string](ctx, `select id::text from crawl.audit_runs
		where day = ?::date and finished_at is not null and "only" is null limit 1`, Day(now))
	return len(ids) > 0, err
}

// PruneRuns deletes runs past AUDIT_KEEP_DAYS, and runs that died unfinished (started over 6 hours ago), with their results.
func PruneRuns(ctx context.Context, cfg Config) error {
	if _, err := db.Exec(ctx, `delete from crawl.audit_runs where day < current_date - ?::int`, cfg.KeepDays); err != nil {
		return err
	}
	_, err := db.Exec(ctx, `delete from crawl.audit_runs where finished_at is null and started_at < now() - interval '6 hours'`)
	return err
}

// Run runs one audit: of every ATS, or of only those named.
func Run(ctx context.Context, h *fetch.Client, cfg Config, only []job.ATS, log logline.Func) (Summary, error) {
	if log == nil {
		log = func(string, map[string]any) {}
	}
	day := Day(time.Now())
	var onlyCol *pg.Strings
	if len(only) > 0 {
		s := make(pg.Strings, len(only))
		for i, a := range only {
			s[i] = string(a)
		}
		onlyCol = &s
	}
	runID, err := db.SelectOne[string](ctx, `insert into crawl.audit_runs (day, "only") values (?::date, ?) returning id::text`, day, onlyCol)
	if err != nil {
		return Summary{}, err
	}
	boards, err := sampleBoards(ctx, cfg, only)
	if err != nil {
		return Summary{}, err
	}
	jobs := 0
	for _, b := range boards {
		jobs += len(b.Jobs)
	}
	log("audit_start", map[string]any{"day": day, "runId": runID, "boards": len(boards), "jobs": jobs})

	// One queue per ATS, its boards in a random order, worked one board at a time.
	// Each ATS its share of the cap: what's left over the ATSs not yet started, so every ATS gets at
	// least AUDIT_MAX_REQUESTS / ATSs (one big list can't starve the rest), and what one leaves unused
	// goes to those after it: the cheapest first, so the costly ones get the most. Cost: the sampled
	// jobs and the boards' lists as we hold them (an ATS read in pages, SmartRecruiters or Oracle,
	// pays per page of a big board; one with few jobs sampled on huge boards is not cheap). An ATS
	// that spends its share stops; the board it stops in isn't counted.
	rand.Shuffle(len(boards), func(i, j int) { boards[i], boards[j] = boards[j], boards[i] })
	queues := groupBy(boards, func(b BoardSample) job.ATS { return b.Source })
	cost := func(q []BoardSample) int {
		n := 0
		for _, b := range q {
			n += len(b.Jobs) + len(b.Known)
		}
		return n
	}
	slices.SortStableFunc(queues, func(a, b []BoardSample) int { return cost(a) - cost(b) })

	type use struct {
		source          job.ATS
		requests, share int
		cut             bool
	}
	var (
		mu      sync.Mutex
		left    = cfg.MaxRequests
		used    []use
		checked int
		stopped atomic.Bool // a worker failed: the others stop at their next request
		failed  error
	)
	next := func() ([]BoardSample, int) {
		mu.Lock()
		defer mu.Unlock()
		if len(queues) == 0 || stopped.Load() {
			return nil, 0
		}
		q := queues[0]
		queues = queues[1:]
		share := left / (len(queues) + 1)
		left -= share
		return q, share
	}
	worker := func() error {
		for q, share := next(); q != nil; q, share = next() {
			b := newBudget(share, &stopped)
			err := func() error {
				for _, board := range q {
					results, err := checkBoard(ctx, board, h.Counted(b.take), time.Now())
					if err != nil {
						if stops(err) && ctx.Err() == nil {
							return nil
						}
						return err
					}
					// A source that caught the refusal and went on read the list in part: the board isn't counted.
					if b.spent.Load() || stopped.Load() {
						return nil
					}
					if err := storeResults(ctx, runID, results); err != nil {
						return err
					}
					mu.Lock()
					checked += len(results)
					mu.Unlock()
				}
				return nil
			}()
			mu.Lock()
			n := int(b.requests.Load())
			left += share - n
			used = append(used, use{q[0].Source, n, share, b.spent.Load()})
			mu.Unlock()
			if err != nil {
				return err
			}
		}
		return nil
	}
	var wg sync.WaitGroup
	for range cfg.Concurrency {
		wg.Go(func() {
			if err := worker(); err != nil {
				stopped.Store(true) // the others stop at their next request, so nothing of this run outlives it
				mu.Lock()
				if failed == nil {
					failed = err
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if failed != nil {
		return Summary{}, failed
	}

	s := Summary{RunID: runID, Day: day, Jobs: jobs, Checked: checked}
	cutATS := []job.ATS{}
	perATS := map[string]string{}
	for _, u := range used {
		s.Requests += u.requests
		if u.cut {
			cutATS = append(cutATS, u.source)
		}
		perATS[string(u.source)] = fmt.Sprintf("%d/%d", u.requests, u.share)
	}
	s.Cut = len(cutATS) > 0
	if _, err := db.Exec(ctx, `update crawl.audit_runs set finished_at = now(), jobs = ?, checked = ?, requests = ?, cut = ? where id = ?::uuid`,
		s.Jobs, s.Checked, s.Requests, s.Cut, runID); err != nil {
		return s, err
	}
	log("audit_done", map[string]any{"runId": s.RunID, "day": s.Day, "jobs": s.Jobs, "checked": s.Checked, "requests": s.Requests, "cut": s.Cut, "cutAts": cutATS, "perAts": perATS})
	return s, nil
}

// budget counts every request an ATS's boards start and refuses (Stopped)
// once max have gone out or the run is stopped.
type budget struct {
	max      int64
	requests atomic.Int64
	spent    atomic.Bool
	stopped  *atomic.Bool
}

func newBudget(max int, stopped *atomic.Bool) *budget {
	return &budget{max: int64(max), stopped: stopped}
}

func (b *budget) take() error {
	if b.stopped.Load() {
		return &Stopped{Reason: "run stopped"}
	}
	if b.requests.Add(1) > b.max {
		b.requests.Add(-1)
		b.spent.Store(true)
		return &Stopped{Reason: "request cap reached"}
	}
	return nil
}

type resultRow struct {
	RunID   string          `db:"run_id"`
	Source  string          `db:"source"`
	FeedID  string          `db:"feed_id"`
	JobID   string          `db:"job_id"`
	Sample  string          `db:"sample"`
	Verdict string          `db:"verdict"`
	Fields  pg.Strings      `db:"fields"`
	Detail  db.JSON[Detail] `db:"detail"`
}

func storeResults(ctx context.Context, runID string, results []JobResult) error {
	if len(results) == 0 {
		return nil
	}
	rows := make([]resultRow, len(results))
	for i, r := range results {
		fields := make(pg.Strings, len(r.Fields))
		for k, f := range r.Fields {
			fields[k] = string(f)
		}
		rows[i] = resultRow{runID, string(r.Job.Source), r.Job.FeedID, r.Job.ID, string(r.Job.Sample), string(r.Verdict), fields, db.NewJSON(r.Detail)}
	}
	_, err := db.Exec(ctx, `insert into crawl.audit_results (run_id, source, feed_id, job_id, sample, verdict, fields, detail) values ?
		on conflict do nothing`, db.Rows(rows, "run_id", "source", "feed_id", "job_id", "sample", "verdict", "fields", "detail"))
	return err
}

type sampleRow struct {
	ID             string               `db:"id"`
	FeedID         string               `db:"feed_id"`
	Source         string               `db:"source"`
	Slug           string               `db:"slug"`
	Identifier     string               `db:"identifier"`
	Status         string               `db:"status"`
	Title          string               `db:"title"`
	URL            string               `db:"url"`
	ApplyURL       *string              `db:"apply_url"`
	Locations      db.JSON[[]job.Place] `db:"locations"`
	WorkplaceType  *string              `db:"workplace_type"`
	SalaryMin      *float64             `db:"salary_min"`
	SalaryMax      *float64             `db:"salary_max"`
	SalaryCurrency *string              `db:"salary_currency"`
	SalaryUnit     *string              `db:"salary_unit"`
	ValidThrough   *time.Time           `db:"valid_through"`
}

// sampleBoards is the day's sample, grouped by board. Open jobs: each kept
// with a chance of about 3×n / the ATS's open jobs (one pass, no sort of
// every job), then n per ATS at random: every open job of an ATS has the same
// chance. Closed: n per ATS of those closed in the last few days.
func sampleBoards(ctx context.Context, cfg Config, only []job.ATS) ([]BoardSample, error) {
	args := []any{cfg.OpenPerATS, cfg.ClosedDays}
	sources := ""
	if len(only) > 0 {
		sources = "and f.source in (?)"
		args = append(args, db.In(only))
	}
	args = append(args, cfg.OpenPerATS, cfg.ClosedPerATS)
	rows, err := db.Select[sampleRow](ctx, `
		with rate as (
			select source, least(1.0, 3.0 * ?::int / greatest(sum(open_jobs), 1)) as p
			from crawl.feeds group by source
		), picked as (
			select j.id, j.status, row_number() over (partition by f.source, j.status order by random()) as rn
			from app.jobs j join crawl.feeds f on f.id = j.feed_id join rate r on r.source = f.source
			where ((j.status = 'open' and random() < r.p)
				or (j.status = 'closed' and j.closed_at > now() - make_interval(days => ?::int)))
				`+sources+`
		)
		select j.id::text, j.feed_id::text, f.source, f.slug, j.identifier, j.status, j.title, j.url, j.apply_url, j.locations,
			j.workplace_type, j.salary_min::float8, j.salary_max::float8, j.salary_currency, j.salary_unit, j.valid_through
		from picked p join app.jobs j on j.id = p.id join crawl.feeds f on f.id = j.feed_id
		where (p.status = 'open' and p.rn <= ?::int) or (p.status = 'closed' and p.rn <= ?::int)`, args...)
	if err != nil {
		return nil, err
	}

	byFeed := map[string]*BoardSample{}
	var order []string
	for _, r := range rows {
		b := byFeed[r.FeedID]
		if b == nil {
			b = &BoardSample{FeedID: r.FeedID, Source: job.ATS(r.Source), Slug: r.Slug}
			byFeed[r.FeedID] = b
			order = append(order, r.FeedID)
		}
		b.Jobs = append(b.Jobs, r.sampled())
	}
	// Every identifier we hold for the board (a per-job source's list read checks them: iCIMS).
	type knownRow struct {
		FeedID string     `db:"feed_id"`
		IDs    pg.Strings `db:"ids"`
	}
	for chunk := range slices.Chunk(order, 500) {
		known, err := db.Select[knownRow](ctx, `select feed_id::text, array_agg(identifier) as ids from app.jobs
			where feed_id in (?) and status = 'open' group by feed_id`, db.In(chunk))
		if err != nil {
			return nil, err
		}
		for _, k := range known {
			byFeed[k.FeedID].Known = k.IDs
		}
	}
	out := make([]BoardSample, len(order))
	for i, id := range order {
		out[i] = *byFeed[id]
	}
	return out, nil
}

func (r sampleRow) sampled() SampledJob {
	s := SampledJob{
		ID: r.ID, FeedID: r.FeedID, Source: job.ATS(r.Source), Slug: r.Slug, Identifier: r.Identifier,
		Sample: Sample(r.Status), Title: r.Title, URL: r.URL, Locations: r.Locations.V, ValidThrough: r.ValidThrough,
	}
	if r.ApplyURL != nil {
		s.ApplyURL = *r.ApplyURL
	}
	if r.WorkplaceType != nil {
		s.WorkplaceType = job.WorkplaceType(*r.WorkplaceType)
	}
	if r.SalaryMin != nil {
		s.SalaryMin = *r.SalaryMin
	}
	if r.SalaryMax != nil {
		s.SalaryMax = *r.SalaryMax
	}
	if r.SalaryCurrency != nil {
		s.SalaryCurrency = *r.SalaryCurrency
	}
	if r.SalaryUnit != nil {
		s.SalaryUnit = job.SalaryUnit(*r.SalaryUnit)
	}
	return s
}

// groupBy groups xs by key, groups in the order their first item comes.
func groupBy[T any, K comparable](xs []T, key func(T) K) [][]T {
	at := map[K]int{}
	var out [][]T
	for _, x := range xs {
		k := key(x)
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], x)
	}
	return out
}
