package discover

// The scheduled discovery jobs (run one at a time by scheduler.go). Each is a
// slice of one way (the same code crawl:discover runs) that resumes from a
// cursor kept in crawl.discover_state, so a run finds what the last one
// didn't instead of repeating it:
//
//   job_text                      daily   jobs added since the last id read (no network)
//   ats_directory:sitemaps        weekly  Pinpoint, Gem, JOIN sitemaps, read whole (a few requests)
//   ats_directory:smartrecruiters monthly the company-lookup walk, continued from its frontier
//   ats_directory:workable        monthly the job search, continued from its page token
//   common_crawl                  weekly  snapshots not read yet (ids kept)
//
// Employer websites aren't a job here: the enricher reads every employer's
// homepage monthly and runs the careers-page check on it then.
// Every job runs only in quiet hours and never while the crawler is behind
// (the scheduler's gate, config.go).
//
// Cursors are stored as the TypeScript discoverer wrote them (same JSON
// shapes), so either one carries on from where the other got to.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"time"
)

// JobRun is what a job gets for one run.
type JobRun struct {
	Run *Run
	Cfg Config
	// Cursor is where the last run got to; nil = never ran (or starting over).
	Cursor json.RawMessage
	// Checkpoint saves a cursor now, so a crash mid-run loses little.
	Checkpoint func(cursor any) error
}

// JobResult is how a run ended.
type JobResult struct {
	// Cursor is kept for the next run (nil = start over).
	Cursor any
	// Note is said in crawl:stats: where the walk stands.
	Note string
	// Refusal: a run that stopped on a refusal (429…): kept as the last error, retried after a back-off, cursor kept.
	Refusal string
}

// Job is one scheduled slice of a way.
type Job struct {
	Name string
	// Way is the way it is, for found_via.
	Way       FoundVia
	EveryDays func(cfg Config) int
	Run       func(ctx context.Context, r JobRun) (JobResult, error)
}

// cursorOf reads a stored cursor into v; false when there is none.
func cursorOf(raw json.RawMessage, v any) (bool, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return false, nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return false, fmt.Errorf("cursor: %w", err)
	}
	return true, nil
}

// isoNow is a time as JavaScript's toISOString writes it (the TypeScript cursors' form).
func isoNow() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func isoDay(iso string) string {
	if len(iso) < 10 {
		return iso
	}
	return iso[:10]
}

// ── job_text ────────────────────────────────────────────────────────────────

type jobTextCursor struct {
	After string `json:"after,omitempty"`
}

var jobTextJob = Job{
	Name:      "job_text",
	Way:       ViaJobText,
	EveryDays: func(cfg Config) int { return cfg.JobTextDays },
	Run: func(ctx context.Context, j JobRun) (JobResult, error) {
		var c jobTextCursor
		if _, err := cursorOf(j.Cursor, &c); err != nil {
			return JobResult{}, err
		}
		after, err := ReadJobText(ctx, j.Run, c.After, 2000, func(a string) error { return j.Checkpoint(jobTextCursor{After: a}) })
		if err != nil {
			return JobResult{}, err
		}
		return JobResult{Cursor: jobTextCursor{After: after}}, nil
	},
}

// ── ats_directory:sitemaps ──────────────────────────────────────────────────

var atsSitemapsJob = Job{
	Name:      "ats_directory:sitemaps",
	Way:       ViaATSDirectory,
	EveryDays: func(cfg Config) int { return cfg.SitemapsDays },
	Run: func(ctx context.Context, j JobRun) (JobResult, error) {
		return JobResult{}, Sitemaps(ctx, j.Run, 100)
	},
}

// ── ats_directory:smartrecruiters ───────────────────────────────────────────

type srCursor struct {
	Frontier  *SrFrontier `json:"frontier"`
	StartedAt string      `json:"startedAt"`
	DoneAt    string      `json:"doneAt,omitempty"`
}

func srFresh() *srCursor { return &srCursor{Frontier: SrStart(), StartedAt: isoNow()} }

var atsSmartRecruitersJob = Job{
	Name:      "ats_directory:smartrecruiters",
	Way:       ViaATSDirectory,
	EveryDays: func(cfg Config) int { return cfg.SmartRecruitersDays },
	Run: func(ctx context.Context, j JobRun) (JobResult, error) {
		c := &srCursor{}
		had, err := cursorOf(j.Cursor, c)
		if err != nil {
			return JobResult{}, err
		}
		if !had || c.Frontier == nil {
			c = srFresh()
		}
		if c.Frontier.Done() {
			began, err := time.Parse(time.RFC3339, c.StartedAt)
			if err != nil {
				return JobResult{}, fmt.Errorf("cursor startedAt: %w", err)
			}
			restart := began.Add(time.Duration(j.Cfg.SmartRecruitersRestartDays) * 24 * time.Hour)
			if time.Now().Before(restart) {
				return JobResult{Cursor: c, Note: fmt.Sprintf("walk done %s; starts over after %s", isoDay(c.DoneAt), restart.UTC().Format("2006-01-02"))}, nil
			}
			c = srFresh()
		}
		requests, refusal, err := SmartRecruiters(ctx, j.Run, c.Frontier, j.Cfg.SmartRecruitersRequests, func() error { return j.Checkpoint(c) })
		if err != nil {
			return JobResult{}, err
		}
		if c.Frontier.Done() {
			c.DoneAt = isoNow()
		}
		note := fmt.Sprintf("%d lookups; %d hot + %d cold prefixes left (walk began %s)", requests, len(c.Frontier.Hot), len(c.Frontier.Cold), isoDay(c.StartedAt))
		if c.DoneAt != "" {
			note = fmt.Sprintf("walk done after %d lookups this run", requests)
		}
		return JobResult{Cursor: c, Refusal: refusal, Note: note}, nil
	},
}

// ── ats_directory:workable ──────────────────────────────────────────────────

type workableJobCursor struct {
	WorkableCursor
	StartedAt string `json:"startedAt"`
	Pages     int    `json:"pages"`
}

var atsWorkableJob = Job{
	Name:      "ats_directory:workable",
	Way:       ViaATSDirectory,
	EveryDays: func(cfg Config) int { return cfg.WorkableDays },
	Run: func(ctx context.Context, j JobRun) (JobResult, error) {
		c := &workableJobCursor{}
		had, err := cursorOf(j.Cursor, c)
		if err != nil {
			return JobResult{}, err
		}
		if !had {
			c = &workableJobCursor{StartedAt: isoNow()}
		}
		opts := SiteCheckOptions{Limit: math.MaxInt, Concurrency: j.Cfg.CareersConcurrency, MaxPages: 4}
		walk, err := Workable(ctx, j.Run, &c.WorkableCursor, j.Cfg.WorkablePages, opts, func() error { return j.Checkpoint(c) })
		if err != nil {
			return JobResult{}, err
		}
		c.Pages += walk.Pages
		if walk.Ended {
			// The next run walks the search again from the first page (checked sites are skipped).
			return JobResult{Refusal: walk.Refusal, Note: fmt.Sprintf("reached the end after %d pages (walk began %s)", c.Pages, isoDay(c.StartedAt))}, nil
		}
		return JobResult{Cursor: c, Refusal: walk.Refusal, Note: fmt.Sprintf("%d pages into the search (walk began %s)", c.Pages, isoDay(c.StartedAt))}, nil
	},
}

// ── common_crawl ────────────────────────────────────────────────────────────

// ccCursor is the snapshots read whole, and the one under way: hosts done, page progress on the rest, runs spent on it.
type ccCursor struct {
	Done    []string   `json:"done"`
	Current *ccCurrent `json:"current,omitempty"`
}

type ccCurrent struct {
	ID    string       `json:"id"`
	Hosts []string     `json:"hosts"`
	Pages HostProgress `json:"pages"`
	Runs  int          `json:"runs"`
}

var commonCrawlJob = Job{
	Name:      "common_crawl",
	Way:       ViaCommonCrawl,
	EveryDays: func(cfg Config) int { return cfg.CommonCrawlDays },
	Run: func(ctx context.Context, j JobRun) (JobResult, error) {
		c := &ccCursor{}
		if _, err := cursorOf(j.Cursor, c); err != nil {
			return JobResult{}, err
		}
		if c.Done == nil {
			c.Done = []string{}
		}
		client := ccClient()
		all, err := snapshots(j.Run.Stop, client)
		if err != nil {
			return JobResult{}, err
		}
		// Only the newest few: when a newer snapshot appears, a half-read older one
		// that falls out of them is dropped (its URLs mostly recur in the newer one).
		var todo []Snapshot
		for _, s := range all[:min(j.Cfg.CommonCrawlSnapshots, len(all))] {
			if !slices.Contains(c.Done, s.ID) {
				todo = append(todo, s)
			}
		}
		if len(todo) == 0 {
			last := "none"
			if len(c.Done) > 0 {
				last = c.Done[len(c.Done)-1]
			}
			return JobResult{Cursor: c, Note: "no new snapshot (last read " + last + ")"}, nil
		}
		for _, s := range todo {
			if j.Run.Stopped() {
				break
			}
			current := c.Current
			if current == nil || current.ID != s.ID {
				current = &ccCurrent{ID: s.ID, Hosts: []string{}, Pages: HostProgress{}}
			}
			if current.Pages == nil {
				current.Pages = HostProgress{}
			}
			current.Runs++
			c.Current = current
			hosts := map[string]bool{}
			for _, h := range current.Hosts {
				hosts[h] = true
			}
			hostList := func() []string {
				// Kept in the order first read, as the TypeScript's set would.
				out := slices.Clone(current.Hosts)
				for h := range hosts {
					if !slices.Contains(out, h) {
						out = append(out, h)
					}
				}
				return out
			}
			save := func() error {
				current.Hosts = hostList()
				return j.Checkpoint(c)
			}
			whole, err := readSnapshot(ctx, j.Run, client, s, hosts, current.Pages, save)
			if err != nil {
				return JobResult{}, err
			}
			current.Hosts = hostList()
			// Stopped (time, deploy): carry on next run. The index often answers 504: failed pages
			// are asked again next run, and a snapshot still not whole after CommonCrawlMaxRuns runs is left as it is.
			if !whole && (j.Run.Stopped() || current.Runs < j.Cfg.CommonCrawlMaxRuns) {
				break
			}
			// Read whole, or given up on: never again. Only the last few ids matter.
			c.Done = append(c.Done, s.ID)
			if len(c.Done) > 24 {
				c.Done = c.Done[len(c.Done)-24:]
			}
			c.Current = nil
			if err := j.Checkpoint(c); err != nil {
				return JobResult{}, err
			}
		}
		if cur := c.Current; cur != nil {
			left := 0
			for _, p := range cur.Pages {
				left += len(p.Failed)
			}
			return JobResult{Cursor: c, Note: fmt.Sprintf("%s: %d hosts read whole, %d failed pages to retry, run %d", cur.ID, len(cur.Hosts), left, cur.Runs)}, nil
		}
		return JobResult{Cursor: c, Note: "read " + c.Done[len(c.Done)-1]}, nil
	},
}

// Jobs is every scheduled job, in the TypeScript discoverer's order.
var Jobs = []Job{jobTextJob, atsSitemapsJob, atsSmartRecruitersJob, atsWorkableJob, commonCrawlJob}

// JobNamed is the job of that name, or nil.
func JobNamed(name string) *Job {
	for i := range Jobs {
		if Jobs[i].Name == name {
			return &Jobs[i]
		}
	}
	return nil
}
