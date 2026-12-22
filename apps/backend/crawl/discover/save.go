package discover

// The one way found boards enter the watch list: insert into crawl.feeds with
// how they were found, leave existing feeds untouched, and count new vs
// already there per ATS. A board already there in another letter case counts
// as there, by the same rule as the feeds' unique index (lower(slug), except
// Workday and Oracle, whose site names keep their case). New feeds' first
// checks are spread over one crawl interval, so a big find arrives gradually;
// that first check is the proof: a board that doesn't exist 404s and becomes
// "moved". (The crawler also caps never-proven feeds at about half its slots.)
//
// A stand-in: the same saver lives in app/crawl/careers (the enricher port),
// and at merge this file's FeedSaver (NewFeedSaver, Save, Total, Totals,
// Report) and FoundVia are taken from there.

import (
	"app/crawl/careers"
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"app/crawl/config"
	"app/crawl/job"
	"app/crawl/shapes"
)

// FoundVia is how a feed was found (crawl.feeds.found_via). 'seed' is data/companies.json.
type FoundVia string

const (
	ViaCommonCrawl  FoundVia = "common_crawl"
	ViaJobText      FoundVia = "job_text"
	ViaCareersPage  FoundVia = "careers_page"
	ViaATSDirectory FoundVia = "ats_directory"
	ViaStapply      FoundVia = "stapply"
)

type count struct{ found, added int }

// FeedSaver saves one run's found boards. Safe for several goroutines (the
// careers-page checks run side by side): one save at a time.
type FeedSaver struct {
	mu       sync.Mutex
	foundVia FoundVia
	dry      bool
	only     map[job.ATS]bool
	// Every board this run saw, so the same one found twice counts once.
	seen   map[string]bool
	counts map[job.ATS]*count
	// saver does the writing: careers.Saver, the one way boards enter crawl.feeds.
	saver *careers.Saver
}

// NewFeedSaver makes a saver for one run of one way.
func NewFeedSaver(foundVia FoundVia, dry bool, only map[job.ATS]bool) (*FeedSaver, error) {
	interval, err := config.Int("CRAWL_INTERVAL_MINUTES", 720, 5)
	if err != nil {
		return nil, err
	}
	return &FeedSaver{foundVia: foundVia, dry: dry, only: only, seen: map[string]bool{}, counts: map[job.ATS]*count{},
		saver: &careers.Saver{FoundVia: string(foundVia), IntervalMinutes: interval, Dry: dry}}, nil
}

// Save saves the boards not seen yet this run (a dry run only counts how many are new); how many were new.
func (s *FeedSaver) Save(ctx context.Context, found []shapes.Found) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	bySource := map[job.ATS][]shapes.Found{}
	var order []job.ATS
	for _, f := range found {
		if s.only != nil && !s.only[f.Source] {
			continue
		}
		// The first spelling found this run wins; one board whatever its letter case.
		k := string(f.Source) + ":" + strings.ToLower(f.Company)
		if s.seen[k] {
			continue
		}
		s.seen[k] = true
		if bySource[f.Source] == nil {
			order = append(order, f.Source)
		}
		bySource[f.Source] = append(bySource[f.Source], f)
	}
	added := 0
	for _, source := range order {
		n, err := s.saver.Save(ctx, bySource[source])
		c := s.count(source)
		c.found += len(bySource[source])
		c.added += n
		added += n
		if err != nil {
			return added, err
		}
	}
	return added, nil
}

func (s *FeedSaver) count(source job.ATS) *count {
	c := s.counts[source]
	if c == nil {
		c = &count{}
		s.counts[source] = c
	}
	return c
}

// Total is the boards found so far, all ATSs.
func (s *FeedSaver) Total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.seen)
}

// Totals is found and new so far, all ATSs.
func (s *FeedSaver) Totals() (found, added int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.totals()
}

func (s *FeedSaver) totals() (found, added int) {
	for _, c := range s.counts {
		found += c.found
		added += c.added
	}
	return found, added
}

// Report is one line per ATS, then the total: found, new, already there.
func (s *FeedSaver) Report() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	verb := "new"
	if s.dry {
		verb = "would be new"
	}
	type entry struct {
		source job.ATS
		c      count
	}
	var entries []entry
	for source, c := range s.counts {
		entries = append(entries, entry{source, *c})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].c.found != entries[j].c.found {
			return entries[i].c.found > entries[j].c.found
		}
		return entries[i].source < entries[j].source
	})
	var lines []string
	for _, e := range entries {
		lines = append(lines, fmt.Sprintf("  %-16s %d found, %d %s, %d already there", e.source, e.c.found, e.c.added, verb, e.c.found-e.c.added))
	}
	found, added := s.totals()
	lines = append(lines, fmt.Sprintf("  %-16s %d found, %d %s, %d already there", "all", found, added, verb, found-added))
	return strings.Join(lines, "\n")
}
