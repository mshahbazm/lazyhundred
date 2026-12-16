// Package admin is the admin area: our staff's view over every company, job,
// board and person, and the few changes staff may make (admin role, plan,
// revoking a data key), each logged in app.admin_log_entries in the write's
// transaction with what it was before and after.
//
// Sizes to keep in mind: ~1.5M open jobs, ~47k companies. Lists page by
// cursor on an index (never offsets, never a total over app.jobs); the counts
// that read the whole job table (crawl/counts, the same as `crawl:stats`) are
// worked out at most every few minutes and shared through the cache.
package admin

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/crawl/counts"
)

const (
	// countsKey holds the overview and crawl health in the cache store,
	// shared by every process.
	countsKey = "admin:counts:v2"
	// countsFor is how long the counts are kept before they are worked out
	// again; recountAfter the least age a "count again" asks for.
	countsFor    = 5 * time.Minute
	recountAfter = 30 * time.Second
)

// Counts are the overview and the crawl health, from one pass.
type Counts struct {
	Overview Overview    `json:"overview"`
	Health   CrawlHealth `json:"health"`
}

type Overview struct {
	ComputedAt time.Time `json:"computedAt"`
	Companies  struct {
		Total        int64 `json:"total"`
		WithOpenJobs int64 `json:"withOpenJobs"`
		New7d        int64 `json:"new7d"`
	} `json:"companies"`
	Boards struct {
		Total        int64 `json:"total"`
		Watched      int64 `json:"watched"`
		NeverChecked int64 `json:"neverChecked"`
		WithOpenJobs int64 `json:"withOpenJobs"`
		Failing      int64 `json:"failing"`
		DueNow       int64 `json:"dueNow"`
	} `json:"boards"`
	Jobs struct {
		Open      int64 `json:"open"`
		New24h    int64 `json:"new24h"`
		New7d     int64 `json:"new7d"`
		Closed24h int64 `json:"closed24h"`
	} `json:"jobs"`
	Users    UserCounts `json:"users"`
	AI       AICounts   `json:"ai"`
	Accuracy *Accuracy  `json:"accuracy"`
}

type UserCounts struct {
	Total       int64 `db:"total" json:"total"`
	New7d       int64 `db:"new_7d" json:"new7d"`
	ActiveToday int64 `db:"active_today" json:"activeToday"`
	Paid        int64 `db:"paid" json:"paid"`
	Admins      int64 `db:"admins" json:"admins"`
}

// Accuracy is the last truth audit, weighted by open jobs: the share of
// sampled open jobs live and correct.
type Accuracy struct {
	LiveCorrect  float64 `json:"liveCorrect"`
	Low          float64 `json:"low"`
	High         float64 `json:"high"`
	CoveredShare float64 `json:"coveredShare"`
}

type CrawlHealth struct {
	ComputedAt time.Time             `json:"computedAt"`
	ATS        []AtsHealth           `json:"ats"`
	Emptied    []counts.EmptiedBoard `json:"emptied"`
	Discovery  []counts.DiscoveryJob `json:"discovery"`
	Details    map[string]int64      `json:"details"`
}

type AtsHealth struct {
	Source         string           `json:"source"`
	Active         int64            `json:"active"`
	Moved          int64            `json:"moved"`
	Dead           int64            `json:"dead"`
	WithOpenJobs   int64            `json:"withOpenJobs"`
	NeverChecked   int64            `json:"neverChecked"`
	OpenJobs       int64            `json:"openJobs"`
	DueNew         int64            `json:"dueNew"`
	DueKnown       int64            `json:"dueKnown"`
	OldestDueHours *int64           `json:"oldestDueHours"`
	Failing        map[string]int64 `json:"failing"`
	Audit          *Audit           `json:"audit"`
}

// Audit is an ATS's latest finished truth audit (open sample), as shares.
type Audit struct {
	Day         string  `json:"day"`
	Sampled     int64   `json:"sampled"`
	Boards      int64   `json:"boards"`
	LiveCorrect float64 `json:"liveCorrect"`
	Low         float64 `json:"low"`
	High        float64 `json:"high"`
	Stale       float64 `json:"stale"`
	Wrong       float64 `json:"wrong"`
	Missing     float64 `json:"missing"`
	Unreachable float64 `json:"unreachable"`
}

// Snapshot is the counts as last worked out, kept countsFor. fresh works them
// out again if they are at least recountAfter old. One process counts at a
// time; the others wait for it and read what it stored.
func Snapshot(ctx context.Context, fresh bool) (Counts, error) {
	if held, ok := heldCounts(ctx, fresh); ok {
		return held, nil
	}
	var out Counts
	err := cache.Lock(countsKey+":counting", 5*time.Minute).BlockRun(ctx, 2*time.Minute, func(ctx context.Context) error {
		if held, ok := heldCounts(ctx, fresh); ok {
			out = held
			return nil
		}
		counted, err := count(ctx)
		if err != nil {
			return err
		}
		out = counted
		return cache.Put(ctx, countsKey, counted, countsFor)
	})
	return out, err
}

func heldCounts(ctx context.Context, fresh bool) (Counts, bool) {
	held, ok, err := cache.Get[Counts](ctx, countsKey)
	if err != nil || !ok {
		return Counts{}, false
	}
	if fresh && date.Now(ctx).Sub(held.Overview.ComputedAt) >= recountAfter {
		return Counts{}, false
	}
	return held, true
}

// count runs every count, one at a time: each reads a lot, and the pool
// serves people too.
func count(ctx context.Context) (Counts, error) {
	now := date.Now(ctx)
	companies, err := counts.CountCompanies(ctx)
	if err != nil {
		return Counts{}, err
	}
	boards, err := counts.CountBoards(ctx)
	if err != nil {
		return Counts{}, err
	}
	jobs, err := counts.CountJobs(ctx)
	if err != nil {
		return Counts{}, err
	}
	users, err := countUsers(ctx)
	if err != nil {
		return Counts{}, err
	}
	ai, err := countAI(ctx)
	if err != nil {
		return Counts{}, err
	}
	bySource, err := counts.BoardsBySource(ctx)
	if err != nil {
		return Counts{}, err
	}
	backlog, err := counts.BacklogBySource(ctx)
	if err != nil {
		return Counts{}, err
	}
	failing, err := counts.FailingBySource(ctx)
	if err != nil {
		return Counts{}, err
	}
	audits, err := counts.AccuracyByAts(ctx)
	if err != nil {
		return Counts{}, err
	}
	emptied, err := counts.EmptiedBoards(ctx)
	if err != nil {
		return Counts{}, err
	}
	discovery, err := counts.DiscoveryJobs(ctx)
	if err != nil {
		return Counts{}, err
	}
	details, err := counts.DetailsFilled(ctx)
	if err != nil {
		return Counts{}, err
	}

	var o Overview
	o.ComputedAt = now
	o.Companies.Total, o.Companies.WithOpenJobs, o.Companies.New7d = companies.Total, companies.Open, companies.Week
	o.Boards.Total, o.Boards.Watched, o.Boards.NeverChecked = boards.Total, boards.Active, boards.Never
	o.Boards.WithOpenJobs, o.Boards.Failing, o.Boards.DueNow = boards.Open, boards.Failing, boards.Due
	o.Jobs.Open, o.Jobs.New24h, o.Jobs.New7d, o.Jobs.Closed24h = jobs.Open, jobs.Day, jobs.Week, jobs.ClosedDay
	o.Users = users
	o.AI = ai
	openJobs := map[string]int64{}
	for _, b := range bySource {
		openJobs[b.Source] = b.OpenJobs
	}
	if overall, ok := counts.WeightedAccuracy(audits, openJobs); ok {
		o.Accuracy = &Accuracy{LiveCorrect: overall.P, Low: overall.Low, High: overall.High, CoveredShare: overall.Covered}
	}

	ats := make([]AtsHealth, 0, len(bySource))
	for _, b := range bySource {
		h := AtsHealth{
			Source: b.Source, Active: b.Active, Moved: b.Moved, Dead: b.Dead, WithOpenJobs: b.OpenBoards,
			NeverChecked: b.Never, OpenJobs: b.OpenJobs, Failing: map[string]int64{},
		}
		for _, d := range backlog {
			if d.Source == b.Source {
				h.DueNew, h.DueKnown, h.OldestDueHours = d.Fresh, d.Known, d.OldestHours
			}
		}
		for _, f := range failing {
			if f.Source == b.Source {
				h.Failing[f.Kind] = f.Boards
			}
		}
		for _, a := range audits {
			if a.Source != b.Source || a.Sampled == 0 {
				continue
			}
			share := func(k int64) float64 { return float64(k) / float64(a.Sampled) }
			low, high := a.CI()
			h.Audit = &Audit{
				Day: a.Day, Sampled: a.Sampled, Boards: a.Boards, LiveCorrect: share(a.OK), Low: low, High: high,
				Stale: share(a.Stale), Wrong: share(a.Wrong), Missing: share(a.Missing), Unreachable: share(a.Unreachable),
			}
		}
		ats = append(ats, h)
	}
	if len(emptied) > 50 {
		emptied = emptied[:50]
	}
	return Counts{
		Overview: o,
		Health:   CrawlHealth{ComputedAt: now, ATS: ats, Emptied: emptied, Discovery: discovery, Details: details},
	}, nil
}

func countUsers(ctx context.Context) (UserCounts, error) {
	return db.SelectOne[UserCounts](ctx, `
		select count(*) as total,
		  count(*) filter (where created_at > now() - interval '7 days') as new_7d,
		  count(*) filter (where last_seen_at > now() - interval '1 day') as active_today,
		  count(*) filter (where `+activePlan+` <> 'free') as paid,
		  count(*) filter (where role = 'admin') as admins
		from app.users`)
}

type AICounts struct {
	Day       AIUsage   `json:"day"`
	Month     AIUsage   `json:"month"`
	All       AIUsage   `json:"all"`
	ByPurpose []AIUsage `json:"byPurpose"`
}

type AIUsage struct {
	Period            string `db:"period" json:"-"`
	Purpose           string `db:"purpose" json:"purpose,omitempty"`
	Calls             int64  `db:"calls" json:"calls"`
	InputTokens       int64  `db:"input_tokens" json:"inputTokens"`
	CachedInputTokens int64  `db:"cached_input_tokens" json:"cachedInputTokens"`
	OutputTokens      int64  `db:"output_tokens" json:"outputTokens"`
	ReasoningTokens   int64  `db:"reasoning_tokens" json:"reasoningTokens"`
	CostMicroUSD      int64  `db:"cost_micro_usd" json:"costMicroUsd"`
	UnknownCost       int64  `db:"unknown_cost" json:"unknownCost"`
}

// Count all attempts, including work without a user. Grouping sets give each
// window and purpose its own total in one scan. Older attempts without usage
// could be recorded as zero dollars even when the charge was unknown.
func countAI(ctx context.Context) (AICounts, error) {
	rows, err := db.Select[AIUsage](ctx, `
		select case when in_day then 'day' when in_month then 'month'
		            when purpose is not null then 'purpose' else 'all' end as period,
		  coalesce(purpose, '') as purpose, count(*) as calls,
		  coalesce(sum(input_tokens), 0) as input_tokens,
		  coalesce(sum(cached_input_tokens), 0) as cached_input_tokens,
		  coalesce(sum(output_tokens), 0) as output_tokens,
		  coalesce(sum(reasoning_tokens), 0) as reasoning_tokens,
		  coalesce(sum(cost_micro_usd), 0) as cost_micro_usd,
		  count(*) filter (where cost_micro_usd is null
		    or (input_tokens = 0 and output_tokens = 0 and cost_micro_usd = 0)) as unknown_cost
		from (
		  select purpose, input_tokens, cached_input_tokens, output_tokens, reasoning_tokens, cost_micro_usd,
		    created_at >= now() - interval '24 hours' as in_day,
		    created_at >= now() - interval '30 days' as in_month
		  from app.ai_calls
		) as attempts
		group by grouping sets ((), (in_day), (in_month), (purpose))
		having in_day is not false and in_month is not false
		order by cost_micro_usd desc, purpose`)
	if err != nil {
		return AICounts{}, err
	}
	out := AICounts{ByPurpose: []AIUsage{}}
	for _, row := range rows {
		switch row.Period {
		case "day":
			out.Day = row
		case "month":
			out.Month = row
		case "all":
			out.All = row
		case "purpose":
			out.ByPurpose = append(out.ByPurpose, row)
		}
	}
	return out, nil
}
