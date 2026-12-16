// Package enrich keeps company details current (app.employers): facts worked
// out from each company's open jobs (facts.go), what its homepage says
// (site.go, homepage.go, favicon.go), and its industry from one model call
// (industry.go). Each step picks the employers due, a small batch at a time;
// what is due is kept in the table, so any run resumes where the last one
// stopped. Run by the long-running `enricher` command and by `enrich:backfill`.
package enrich

import (
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/config"
)

// Config is the enricher's settings, from the environment (restart to change).
type Config struct {
	// HomepageDays: read a homepage again after this many days (ENRICH_HOMEPAGE_DAYS, 30).
	HomepageDays int
	// RetryDays: try a homepage that failed again after this many days (ENRICH_RETRY_DAYS, 7).
	RetryDays int
	// Concurrency: homepages read at once, each host at most once a second (ENRICH_CONCURRENCY, 4).
	Concurrency int
	// AIConcurrency: industry calls at once (ENRICH_AI_CONCURRENCY, 2).
	AIConcurrency int
	// AI: the industry call runs only with ENRICH_AI=1. Off by default: a
	// guessed industry isn't worth a model call per company yet, so it waits
	// until a feature needs it. Facts, homepages and the ATS-stated industry
	// run either way.
	AI bool
	// CrawlIntervalMinutes spreads the first checks of boards found on careers
	// pages (the crawler's CRAWL_INTERVAL_MINUTES, 720).
	CrawlIntervalMinutes int
}

// ConfigFrom reads the settings; a bad number stops the app at startup.
func ConfigFrom(env *config.Env) Config {
	return Config{
		HomepageDays:         env.Value("ENRICH_HOMEPAGE_DAYS", 30, atLeastOne("ENRICH_HOMEPAGE_DAYS")),
		RetryDays:            env.Value("ENRICH_RETRY_DAYS", 7, atLeastOne("ENRICH_RETRY_DAYS")),
		Concurrency:          env.Value("ENRICH_CONCURRENCY", 4, atLeastOne("ENRICH_CONCURRENCY")),
		AIConcurrency:        env.Value("ENRICH_AI_CONCURRENCY", 2, atLeastOne("ENRICH_AI_CONCURRENCY")),
		AI:                   strings.TrimSpace(env.String("ENRICH_AI", "")) == "1",
		CrawlIntervalMinutes: env.Value("CRAWL_INTERVAL_MINUTES", 720, atLeastOne("CRAWL_INTERVAL_MINUTES")),
	}
}

func atLeastOne(key string) func(string) (int, error) {
	return func(raw string) (int, error) {
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || n < 1 {
			return 0, fmt.Errorf("%s must be a whole number ≥ 1, got %q", key, raw)
		}
		return n, nil
	}
}
