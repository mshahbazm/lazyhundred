// Package config holds the crawler's settings, from the environment. Every
// number here can change without a code change: set the variable and restart
// the crawler. Names and defaults are the TypeScript crawler's.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Crawl is the crawl loop's settings.
type Crawl struct {
	// Checks adapt to how often a board changes (schedule.IntervalMinutes):
	// half the time since its last change, between these two. A board with no
	// jobs is checked at the max; set min = max for one fixed interval.
	MinIntervalMinutes int
	MaxIntervalMinutes int
	// IntervalMinutes is for a board with no change seen yet. A feed row can override all three.
	IntervalMinutes int
	// Concurrency: feeds fetched at the same time by one crawler process.
	Concurrency int
	// TickSeconds: how often the loop looks for due feeds.
	TickSeconds int
	// MaxBackoffHours caps the exponential back-off after errors.
	MaxBackoffHours int
	// MovedAfter: consecutive 404s before a proven feed counts as moved off that ATS.
	MovedAfter int
	// MovedMinDays: and, for a proven feed, days since its last good check, so a
	// few hours of 404s from a whole ATS host can't move (and close) every board.
	MovedMinDays int
	// UnprovenMovedAfter: the same for a feed that never had a good check.
	UnprovenMovedAfter int
	// MovedRecheckDays: a moved feed is checked again this often, in case its board comes back.
	MovedRecheckDays int
	// FirstCheckDetails: a board's first check reads at most this many new jobs' text.
	FirstCheckDetails int
	// DeadAfter: consecutive failures before a feed is given up on (a shape error on a proven feed never ends it).
	DeadAfter int
	// Shards / ShardIndex split the work across processes: each takes a stable share of feeds.
	Shards     int
	ShardIndex int
	// CloseAfterMisses: a job missing from this many successful checks in a row is closed.
	CloseAfterMisses int
	// DeleteClosedAfterDays: closed jobs are deleted this many days after closing.
	DeleteClosedAfterDays int
	// SeedFile is the company list crawl:seed loads into crawl.feeds.
	SeedFile string
	// MaxJobsPerCompany: development only, keep at most this many jobs per feed (0 = all).
	// A capped list is partial, so it never counts the rest as missing.
	MaxJobsPerCompany int
}

// Load reads the settings from the environment, failing on a bad value.
func Load() (Crawl, error) {
	var errs []error
	n := func(key string, fallback, min int) int {
		v, err := Int(key, fallback, min)
		if err != nil {
			errs = append(errs, err)
		}
		return v
	}
	c := Crawl{
		IntervalMinutes:       n("CRAWL_INTERVAL_MINUTES", 720, 5),
		MinIntervalMinutes:    n("CRAWL_MIN_INTERVAL_MINUTES", 360, 5),
		MaxIntervalMinutes:    n("CRAWL_MAX_INTERVAL_MINUTES", 2880, 5),
		Concurrency:           n("CRAWL_CONCURRENCY", 8, 1),
		TickSeconds:           n("CRAWL_TICK_SECONDS", 10, 1),
		MaxBackoffHours:       n("CRAWL_MAX_BACKOFF_HOURS", 168, 1),
		MovedAfter:            n("CRAWL_MOVED_AFTER", 5, 1),
		MovedMinDays:          n("CRAWL_MOVED_MIN_DAYS", 3, 0),
		UnprovenMovedAfter:    n("CRAWL_UNPROVEN_MOVED_AFTER", 2, 1),
		MovedRecheckDays:      n("CRAWL_MOVED_RECHECK_DAYS", 30, 1),
		DeadAfter:             n("CRAWL_DEAD_AFTER", 20, 1),
		FirstCheckDetails:     n("CRAWL_FIRST_CHECK_DETAILS", 25, 1),
		Shards:                n("CRAWL_SHARDS", 1, 1),
		ShardIndex:            n("CRAWL_SHARD_INDEX", 0, 0),
		CloseAfterMisses:      n("CRAWL_CLOSE_AFTER_MISSES", 2, 1),
		DeleteClosedAfterDays: n("CRAWL_DELETE_CLOSED_AFTER_DAYS", 30, 1),
		SeedFile:              os.Getenv("CRAWL_SEED_FILE"),
		MaxJobsPerCompany:     n("CRAWL_MAX_JOBS_PER_COMPANY", 0, 0),
	}
	if len(errs) > 0 {
		return c, errs[0]
	}
	if c.MinIntervalMinutes > c.MaxIntervalMinutes {
		return c, fmt.Errorf("CRAWL_MIN_INTERVAL_MINUTES (%d) must not be above CRAWL_MAX_INTERVAL_MINUTES (%d)", c.MinIntervalMinutes, c.MaxIntervalMinutes)
	}
	if c.ShardIndex >= c.Shards {
		return c, fmt.Errorf("CRAWL_SHARD_INDEX (%d) must be below CRAWL_SHARDS (%d)", c.ShardIndex, c.Shards)
	}
	return c, nil
}

// Int reads a whole number ≥ min from the environment, or fallback when unset or empty.
func Int(key string, fallback, min int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min {
		return fallback, fmt.Errorf("%s must be a whole number ≥ %d, got %q", key, min, raw)
	}
	return n, nil
}
