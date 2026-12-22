// Package discover finds companies to crawl and adds their boards to
// crawl.feeds: one file per way (common_crawl, job_text, careers_page,
// ats_directory, stapply), every found board saved through save.go with the way as its
// found_via. crawl:discover runs a way by hand; the discoverer (scheduler.go)
// runs slices of them (jobs.go) on its own, carrying on from cursors kept in
// crawl.discover_state.
package discover

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"app/crawl/job"
	"app/crawl/shapes"
)

// Run is what every way of finding companies gets from its caller (the
// command or the scheduler).
//
// Two contexts on purpose: the ctx each way is given runs the database and is
// never cut by a stop, so the item in hand is still saved; Stop ends when the
// run must stop (Ctrl-C, a deploy, the scheduler's time budget), cuts
// in-flight requests short, and is what a way checks between items.
type Run struct {
	// Write nothing: count what would be new.
	Dry bool
	// Only these ATSs (--only), or all (nil). A way may use it to skip work, and Save drops the rest anyway.
	Only map[job.ATS]bool
	// Flag is a `--name value` flag from the command line ("" when not given).
	Flag func(name string) string
	// Stop ends when the run must stop: finish the item in hand, keep the cursor, return.
	Stop context.Context
	// Save adds found boards to crawl.feeds (call it as you go, so a long run keeps what it found); how many of them were new.
	Save func(ctx context.Context, found []shapes.Found) (int, error)
	// Total is the distinct boards saved so far this run (for progress lines).
	Total func() int
	// Out takes progress lines, Err warnings.
	Out, Err io.Writer
}

// Stopped says the run must stop.
func (r *Run) Stopped() bool { return r.Stop.Err() != nil }

// Logf writes one progress line.
func (r *Run) Logf(format string, args ...any) { fmt.Fprintf(r.Out, format+"\n", args...) }

// Warnf writes one warning line.
func (r *Run) Warnf(format string, args ...any) { fmt.Fprintf(r.Err, format+"\n", args...) }

// wants says whether --only allows this ATS.
func (r *Run) wants(source job.ATS) bool { return r.Only == nil || r.Only[source] }

// Way is one way of finding companies.
type Way struct {
	Name FoundVia
	// About is one line for the usage text: what it reads and its own flags.
	About string
	Run   func(ctx context.Context, r *Run) error
}

// Ways is every way, in the order the usage text lists them.
var Ways = []Way{commonCrawlWay, jobTextWay, careersPageWay, atsDirectoryWay, stapplyWay}

// WayFlags are every way's own flags, for the command to declare.
var WayFlags = []string{"batch", "snapshots", "domains", "top", "list", "limit", "concurrency", "pages", "rescan-days", "max-requests"}

// IntFlag is a whole-number flag, or fallback; an error on anything else.
func IntFlag(r *Run, name string, fallback int) (int, error) {
	raw := r.Flag(name)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("--%s must be a whole number, got %q", name, raw)
	}
	return n, nil
}

// nullable is s, or NULL for "".
func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
