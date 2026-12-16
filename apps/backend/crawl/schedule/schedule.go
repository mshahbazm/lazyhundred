// Package schedule decides when each feed is checked next. Pure functions:
// the store saves what they return.
package schedule

import (
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"app/crawl/config"
	"app/crawl/job"
)

// Status is a feed's crawl.feeds status.
type Status string

const (
	Active Status = "active"
	Moved  Status = "moved"
	Dead   Status = "dead"
	// Paused: a board of a disabled source (job.Disabled), kept but never read.
	Paused Status = "paused"
)

// Company is one feed (crawl.feeds row) as the crawler sees it. Zero times are unset.
type Company struct {
	// ID is the feed's row id ("" before it lives in the database).
	ID     string
	Source job.ATS
	// Company is the company's id on that ATS (the feed's slug).
	Company string
	Name    string
	Status  Status
	// IntervalMinutes overrides the default interval for this feed (0 = none).
	IntervalMinutes int
	NextCheckAt     time.Time
	LastCheckedAt   time.Time
	// LastChangedAt: last time its job list changed (a job added, changed or closed).
	LastChangedAt time.Time
	// LastOkAt: last check that read its list (a good check).
	LastOkAt time.Time
	// Failures: consecutive failed checks; reset by a success.
	Failures  int
	LastError string
	// EmployerID: its employer (app.employers), once a check with jobs made or found one.
	EmployerID string
	// ListETag: the ETag of the last list saved whole, tagged with the rules' version.
	ListETag string
	// CatchingUp: a check that read the board's backlog left new jobs unread, so the next turns read backlog too.
	CatchingUp bool
}

// Key is "source:company".
func (c Company) Key() string { return Key(c.Source, c.Company) }

// Key is "source:company".
func Key(source job.ATS, company string) string { return string(source) + ":" + company }

// Outcome is what one check found. Exactly one of OK, Failed, DuplicateOf describes it.
type Outcome struct {
	OK bool
	// Changed: a job added, changed or closed; Empty: the board lists no jobs;
	// Missed: open jobs this check didn't list that aren't closed yet;
	// More: new jobs were left over this check's detail budget;
	// Backlog: its new jobs were on the board before we watched it (ReadsBacklog).
	Changed, Empty bool
	Missed         int
	More, Backlog  bool

	// A failed check: NotFound (a 404 or the like), Shape (the site answered, but
	// not with a list we can read), Error (stored as last_error).
	NotFound, Shape bool
	Error           string

	// DuplicateOf: the board lists only jobs another board of its ATS already lists ("recruitee:transperfect").
	DuplicateOf string
}

// The first retry after a failed check; each further failure doubles it.
const retryAfter = time.Hour

const day = 24 * time.Hour

// IsUnproven: no check has ever read its list. A board just found by discovery
// is here until its first good check; a dead slug stays here while it fails.
func IsUnproven(c Company) bool { return c.LastOkAt.IsZero() }

// AfterCheck is the feed after one check: next check time, failure count, status.
func AfterCheck(c Company, o Outcome, now time.Time, cfg config.Crawl) Company {
	// Another name for a board we have: moved, looked at again on the moved re-check, never an error.
	if o.DuplicateOf != "" {
		c.Status = Moved
		c.Failures = 0
		c.LastError = "duplicate: " + o.DuplicateOf
		c.LastCheckedAt = now
		c.NextCheckAt = now.Add(jitter(time.Duration(cfg.MovedRecheckDays) * day))
		return c
	}
	if o.OK {
		// A moved feed whose re-check reads a list is back.
		next := c
		next.Status = Active
		next.LastOkAt = now
		next.Failures = 0
		next.LastError = ""
		next.LastCheckedAt = now
		if o.Changed {
			next.LastChangedAt = now
		}
		next.NextCheckAt = now.Add(jitter(time.Duration(IntervalMinutes(c, o, now, cfg) * float64(time.Minute))))
		next.CatchingUp = o.Backlog && o.More
		return next
	}

	failures := c.Failures + 1
	// Consecutive 404s before a feed counts as moved: fewer for one that never had
	// a good check (a dead slug from discovery is the usual case), more for a
	// board that was there and may be having a bad hour.
	movedAt := cfg.MovedAfter
	if IsUnproven(c) {
		movedAt = cfg.UnprovenMovedAfter
	}
	// A board that was read before also needs its 404s to have lasted: moving closes its jobs,
	// and a host-wide outage of a few hours must not do that to every board of an ATS.
	goneLongEnough := IsUnproven(c) || now.Sub(c.LastOkAt) >= time.Duration(cfg.MovedMinDays)*day
	// A moved feed stays moved through its re-checks until one reads a list.
	moved := c.Status == Moved || (o.NotFound && failures >= movedAt && goneLongEnough)
	// On a board we have read, a shape error is ours to fix (or a format change to follow), not a sign
	// it is gone: it never dies. On one never read, it is usually a wrong slug, which dies like any other failure.
	dead := failures >= cfg.DeadAfter && !(o.Shape && !IsUnproven(c))
	status := Active
	if dead {
		status = Dead
	} else if moved {
		status = Moved
	}
	// Back off: an hour × 2^(failures-1), capped. Moved: looked at again every CRAWL_MOVED_RECHECK_DAYS.
	var backoff time.Duration
	if status == Moved {
		backoff = time.Duration(cfg.MovedRecheckDays) * day
	} else {
		backoff = time.Duration(math.Min(float64(retryAfter)*math.Pow(2, float64(failures-1)), float64(time.Duration(cfg.MaxBackoffHours)*time.Hour)))
	}
	c.Failures = failures
	c.Status = status
	c.LastError = clip(o.Error, 500)
	c.LastCheckedAt = now
	c.NextCheckAt = now.Add(jitter(backoff))
	return c
}

// clip keeps the first n UTF-16 units' worth of s (as JS slice), never splitting a character.
func clip(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r > 0xFFFF {
			w = 2
		}
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}

// IntervalMinutes is the minutes to the next check after a good one. A feed's
// own interval wins. Otherwise half the time since the board last changed,
// between the min and max. A board with no jobs: the max. One that has never
// changed yet: the default.
func IntervalMinutes(c Company, o Outcome, now time.Time, cfg config.Crawl) float64 {
	// New jobs left unread: due again at once, behind every board already overdue.
	if o.More {
		return 0
	}
	if c.IntervalMinutes > 0 {
		return float64(c.IntervalMinutes)
	}
	// A job not listed closes after more misses: check again soon.
	if o.Missed > 0 {
		return float64(cfg.MinIntervalMinutes)
	}
	if o.Empty {
		return float64(cfg.MaxIntervalMinutes)
	}
	var changedAt time.Time
	if o.Changed {
		changedAt = now
	} else {
		changedAt = c.LastChangedAt
	}
	if changedAt.IsZero() {
		return float64(cfg.IntervalMinutes)
	}
	quiet := now.Sub(changedAt).Minutes()
	return math.Min(float64(cfg.MaxIntervalMinutes), math.Max(float64(cfg.MinIntervalMinutes), quiet/2))
}

// ReadsBacklog: the jobs this check finds new were on the board before we
// watched it (jobs.pre_existing): its first good read, the turns that read the
// rest of that first list (CatchingUp), or a read after a gap longer than two
// of its longest intervals.
func ReadsBacklog(c Company, now time.Time, cfg config.Crawl) bool {
	if IsUnproven(c) || c.CatchingUp {
		return true
	}
	longest := time.Duration(max(cfg.MaxIntervalMinutes, c.IntervalMinutes)) * time.Minute
	return now.Sub(c.LastOkAt) > 2*longest
}

// UnprovenSlots: how many of one process's slots unproven feeds may hold, about half.
func UnprovenSlots(concurrency int) int { return max(1, concurrency/2) }

// ATSUnprovenSlots: of one ATS's slots, how many its unproven feeds take before its proven ones get a turn.
func ATSUnprovenSlots(slots int) int { return max(1, slots/2) }

// ATSSlots: one ATS never holds more than half the slots, whatever its own MaxInFlight says (0 = no limit).
func ATSSlots(maxInFlight, concurrency int) int {
	half := max(1, concurrency/2)
	if maxInFlight > 0 && maxInFlight < half {
		return maxInFlight
	}
	return half
}

// SiteOf is the site a feed is read from, the unit a request gap belongs to
// (see fetch.PaceKey): one site is read by one crawler process, so each site
// sees one address and one gap, however many processes run. An ATS whose
// boards share one backend is one site; Workday is one per data centre (the
// label before its site name in the board's id, "acme/wd5/Careers"), since
// each data centre is its own set of servers.
func SiteOf(source job.ATS, company string) string {
	if source == job.Workday {
		if parts := strings.Split(company, "/"); len(parts) >= 2 {
			return string(source) + ":" + parts[1]
		}
	}
	return string(source)
}

// SplitAcrossShards says whether an ATS's feeds go to different processes
// (Workday's data centres do); any other ATS is read whole by one.
func SplitAcrossShards(source job.ATS) bool { return source == job.Workday }

// ShardOf is which crawler process owns a feed when the work is split: the
// owner of its site (FNV-1a over the site's name).
func ShardOf(source job.ATS, company string, shards int) int {
	if shards <= 1 {
		return 0
	}
	h := uint32(0x811c9dc5)
	for _, b := range []byte(SiteOf(source, company)) {
		h ^= uint32(b)
		h *= 0x01000193
	}
	// FNV-1a's low bits depend only on the bytes' low bits: mix before taking a remainder, so
	// two or four shards share the sites out evenly (murmur3's finalizer).
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	h ^= h >> 16
	return int(h % uint32(shards))
}

// jitter is ±10%, so feeds added together don't stay in lockstep and hit the same host in one burst.
func jitter(d time.Duration) time.Duration {
	return time.Duration(float64(d) * (0.9 + rand.Float64()*0.2))
}
