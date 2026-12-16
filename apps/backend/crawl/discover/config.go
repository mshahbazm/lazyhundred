package discover

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"app/crawl/config"
)

// Config is scheduled discovery's settings (scheduler.go), from the
// environment. Every number can change without a code change: set the
// variable and restart. Names and defaults are the TypeScript discoverer's.
type Config struct {
	// No job runs while more watched boards than this were never checked, so
	// finding never buries crawling: checked before a run starts, and again
	// every BacklogCheckNew new boards during one (it then stops).
	MaxUnchecked    int
	BacklogCheckNew int
	// A job held back by that looks again after this many hours.
	BehindRecheckHours int
	// Jobs run only in these UTC hours [from, to) (wrapping midnight is fine), and stop at its end; nil = any time.
	QuietHours *Hours
	// A job starts only with at least this many minutes of quiet hours left (else it waits for the next night).
	MinQuietMinutesLeft int
	// Longest one run may take; it then stops, keeps its cursor and carries on next time.
	MaxRunMinutes int
	// A job seen for the first time first runs at a random time within this many hours, so a deploy doesn't fire them all.
	FirstRunSpreadHours int
	// After a failure, the next try waits this long, doubling each time (capped at the job's own interval).
	RetryMinutes int
	// The longest the loop sleeps before looking again.
	IdleSeconds int

	// How often each job runs, in days.
	JobTextDays         int
	SitemapsDays        int
	SmartRecruitersDays int
	WorkableDays        int
	CommonCrawlDays     int

	// Sites checked at once (each host at most once a second).
	CareersConcurrency int
	// SmartRecruiters company lookups per run (one a second).
	SmartRecruitersRequests int
	// A finished SmartRecruiters walk starts over from the top this many days after it began (new companies under old prefixes).
	SmartRecruitersRestartDays int
	// Workable job-search pages per run (one a second), plus the careers pages of the new websites they name.
	WorkablePages int
	// The newest this-many Common Crawl snapshots are read (each once); older ones never.
	CommonCrawlSnapshots int
	// A snapshot still not read whole after this many runs (the index often answers 504) is left as it is.
	CommonCrawlMaxRuns int
}

// Hours is a stretch of UTC hours, From inclusive, To exclusive (To < From wraps midnight).
type Hours struct{ From, To int }

// LoadConfig reads the settings from the environment, failing on a bad value.
func LoadConfig() (Config, error) {
	var errs []error
	n := func(key string, fallback, min int) int {
		v, err := config.Int(key, fallback, min)
		if err != nil {
			errs = append(errs, err)
		}
		return v
	}
	quiet, err := hours("DISCOVER_QUIET_HOURS_UTC", "20-4")
	if err != nil {
		errs = append(errs, err)
	}
	c := Config{
		MaxUnchecked:        n("DISCOVER_MAX_UNCHECKED", 20_000, 0),
		BacklogCheckNew:     n("DISCOVER_BACKLOG_CHECK_NEW", 1_000, 1),
		BehindRecheckHours:  n("DISCOVER_BEHIND_RECHECK_HOURS", 6, 1),
		QuietHours:          quiet,
		MinQuietMinutesLeft: n("DISCOVER_MIN_QUIET_MINUTES_LEFT", 60, 0),
		MaxRunMinutes:       n("DISCOVER_MAX_RUN_MINUTES", 360, 1),
		FirstRunSpreadHours: n("DISCOVER_FIRST_RUN_SPREAD_HOURS", 12, 0),
		RetryMinutes:        n("DISCOVER_RETRY_MINUTES", 60, 1),
		IdleSeconds:         n("DISCOVER_IDLE_SECONDS", 300, 1),

		JobTextDays:         n("DISCOVER_JOB_TEXT_DAYS", 1, 1),
		SitemapsDays:        n("DISCOVER_SITEMAPS_DAYS", 7, 1),
		SmartRecruitersDays: n("DISCOVER_SMARTRECRUITERS_DAYS", 30, 1),
		WorkableDays:        n("DISCOVER_WORKABLE_DAYS", 30, 1),
		CommonCrawlDays:     n("DISCOVER_COMMON_CRAWL_DAYS", 7, 1),

		CareersConcurrency:         n("DISCOVER_CAREERS_CONCURRENCY", 16, 1),
		SmartRecruitersRequests:    n("DISCOVER_SMARTRECRUITERS_REQUESTS", 5_000, 1),
		SmartRecruitersRestartDays: n("DISCOVER_SMARTRECRUITERS_RESTART_DAYS", 180, 1),
		WorkablePages:              n("DISCOVER_WORKABLE_PAGES", 9_000, 1),
		CommonCrawlSnapshots:       n("DISCOVER_COMMON_CRAWL_SNAPSHOTS", 1, 1),
		CommonCrawlMaxRuns:         n("DISCOVER_COMMON_CRAWL_MAX_RUNS", 4, 1),
	}
	if len(errs) > 0 {
		return c, errs[0]
	}
	return c, nil
}

var hoursShape = regexp.MustCompile(`^(\d{1,2})-(\d{1,2})$`)

// hours reads "20-4" (from 20:00 to 04:00 UTC); "any" = no limit (nil).
func hours(key, fallback string) (*Hours, error) {
	raw := os.Getenv(key)
	if raw == "" {
		raw = fallback
	}
	raw = strings.TrimSpace(raw)
	if raw == "any" {
		return nil, nil
	}
	m := hoursShape.FindStringSubmatch(raw)
	bad := fmt.Errorf("%s must be \"from-to\" in UTC hours (e.g. 20-4) or \"any\", got %q", key, raw)
	if m == nil {
		return nil, bad
	}
	from, _ := strconv.Atoi(m[1])
	to, _ := strconv.Atoi(m[2])
	if from > 23 || to > 24 || from == to {
		return nil, bad
	}
	return &Hours{From: from, To: to % 24}, nil
}
