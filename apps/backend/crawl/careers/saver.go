package careers

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"go.laravel.com/db"

	"app/crawl/job"
	"app/crawl/shapes"
)

// Saver is the one way found boards enter the watch list: insert into
// crawl.feeds with how they were found, leave existing feeds untouched, and
// count new vs already there. A board already there in another letter case
// counts as there. New feeds' first checks are spread over one crawl
// interval, so a big find arrives gradually; that first check is the proof (a
// board that doesn't exist 404s and becomes "moved").
type Saver struct {
	// FoundVia is how the boards were found (crawl.feeds.found_via): careers_page, job_text, …
	FoundVia string
	// IntervalMinutes spreads new feeds' first checks (CRAWL_INTERVAL_MINUTES, 720).
	IntervalMinutes int
	// Dry counts what would be new and writes nothing.
	Dry bool

	mu    sync.Mutex
	seen  map[string]bool
	found int
	added int
}

// caseless is one board, whatever the letter case of its company id.
func caseless(source job.ATS, company string) string {
	return string(source) + ":" + strings.ToLower(company)
}

// Save saves the boards not seen yet by this Saver; how many were new.
func (s *Saver) Save(ctx context.Context, found []shapes.Found) (int, error) {
	s.mu.Lock()
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	var fresh []shapes.Found
	for _, f := range found {
		if job.Disabled(f.Source) {
			continue
		}
		// The first spelling found wins.
		k := caseless(f.Source, f.Company)
		if !s.seen[k] {
			s.seen[k] = true
			fresh = append(fresh, f)
		}
	}
	s.mu.Unlock()

	added := 0
	for i := 0; i < len(fresh); i += 1000 {
		chunk := fresh[i:min(i+1000, len(fresh))]
		missing, err := s.missing(ctx, chunk)
		if err != nil {
			return added, err
		}
		n := len(missing)
		if !s.Dry && n > 0 {
			if n, err = s.insert(ctx, missing); err != nil {
				return added, err
			}
		}
		added += n
		s.mu.Lock()
		s.found += len(chunk)
		s.added += n
		s.mu.Unlock()
	}
	return added, nil
}

// Totals is found and new so far.
func (s *Saver) Totals() (found, added int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.found, s.added
}

// missing is the boards crawl.feeds doesn't have yet, in any letter case.
func (s *Saver) missing(ctx context.Context, chunk []shapes.Found) ([]shapes.Found, error) {
	tuples := make([]string, len(chunk))
	args := make([]any, 0, 2*len(chunk))
	for i, f := range chunk {
		tuples[i] = "(?, ?)"
		args = append(args, string(f.Source), strings.ToLower(f.Company))
	}
	type have struct {
		Source string `db:"source"`
		Slug   string `db:"slug"`
	}
	rows, err := db.Select[have](ctx, "select source, slug from crawl.feeds where (source, lower(slug)) in ("+strings.Join(tuples, ", ")+")", args...)
	if err != nil {
		return nil, fmt.Errorf("feeds already there: %w", err)
	}
	known := map[string]bool{}
	for _, r := range rows {
		known[caseless(job.ATS(r.Source), r.Slug)] = true
	}
	var out []shapes.Found
	for _, f := range chunk {
		if !known[caseless(f.Source, f.Company)] {
			out = append(out, f)
		}
	}
	return out, nil
}

// insert adds the feeds, due at a random time within one crawl interval;
// how many went in (another process may have added one meanwhile).
func (s *Saver) insert(ctx context.Context, chunk []shapes.Found) (int, error) {
	rows := make([]string, len(chunk))
	args := make([]any, 0, 3*len(chunk)+1)
	for i, f := range chunk {
		rows[i] = "(?, ?, ?, now() + random() * ?::int * interval '1 minute')"
		args = append(args, string(f.Source), f.Company, s.FoundVia, s.IntervalMinutes)
	}
	// No conflict target: both the exact and the caseless unique index count.
	res, err := db.Exec(ctx, "insert into crawl.feeds (source, slug, found_via, next_check_at) values "+
		strings.Join(rows, ", ")+" on conflict do nothing", args...)
	if err != nil {
		return 0, fmt.Errorf("save feeds: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
