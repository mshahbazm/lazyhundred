package discover

// Company websites → their job boards. For each employer's website (or each
// domain in `--domains file`, one per line), read the homepage, then the pages
// that look like its careers page (links saying careers / jobs / join us, plus
// /careers and /jobs), and pick up every ATS board linked, framed or embedded
// there (the Greenhouse embed's `for=`, a Lever or Ashby link, a Workable
// widget, …). What each site showed is kept in crawl.sites, so a site is only
// looked at again after `--rescan-days`. `--top N` checks the top N sites of a
// public top-sites list instead (toplists.go: `--list majestic`, the default,
// CC BY 3.0; or `tranco`, partly non-commercial), to find companies we don't know.
//
// `careers_page [--domains file | --top N [--list name]] [--limit N] [--concurrency N] [--pages N] [--rescan-days N]`
// Polite: robots.txt is honoured, at most `--pages` pages per site after the
// homepage, a size cap per page, one request per host per second.

import (
	"app/crawl/careers"
	"app/crawl/fetch"
	"context"
	"errors"
	"fmt"
	"iter"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"

	"app/crawl/site"
	"app/pg"
)

const siteBatch = 200

// A comment in a domains file.
var comment = regexp.MustCompile(`#.*`)

// Target is one site to check, with its employer when we know it.
type Target struct {
	Domain     string
	EmployerID string // "" = none
}

var careersPageWay = Way{
	Name:  ViaCareersPage,
	About: "boards linked from company websites [--domains file | --top N [--list majestic|tranco|tranco:<id>]] [--limit N] [--concurrency N, default 8] [--pages N, default 4] [--rescan-days N, default 30]",
	Run: func(ctx context.Context, r *Run) error {
		days, err := IntFlag(r, "rescan-days", 30)
		if err != nil {
			return err
		}
		due := RescanDue(days)
		file := r.Flag("domains")
		top, err := IntFlag(r, "top", 0)
		if err != nil {
			return err
		}
		if file != "" && top > 0 {
			return errors.New("--domains and --top: pick one")
		}
		list := r.Flag("list")
		if list == "" {
			list = "majestic"
		}
		opts, err := SiteCheckFlags(r)
		if err != nil {
			return err
		}
		var batches iter.Seq2[[]Target, error]
		switch {
		case file != "":
			b, err := os.ReadFile(file)
			if err != nil {
				return err
			}
			lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
			batches = DomainBatches(ctx, CleanDomains(r, file, lines), due)
		case top > 0:
			domains, err := TopDomains(r.Stop, list, top)
			if err != nil {
				return err
			}
			batches = DomainBatches(ctx, CleanDomains(r, fmt.Sprintf("%s top %d", list, top), domains), due)
		default:
			batches = employerBatches(ctx, due)
		}
		_, _, err = CheckSites(ctx, r, batches, opts)
		return err
	},
}

// SiteCheckOptions say how hard to look.
type SiteCheckOptions struct {
	// Limit is the most sites to check (math.MaxInt = all).
	Limit       int
	Concurrency int
	// MaxPages is the pages read after the homepage.
	MaxPages int
}

// SiteCheckFlags are the careers-page flags: --limit, --concurrency (default 8), --pages (default 4).
func SiteCheckFlags(r *Run) (SiteCheckOptions, error) {
	limit, err := IntFlag(r, "limit", 0)
	if err != nil {
		return SiteCheckOptions{}, err
	}
	if limit == 0 {
		limit = math.MaxInt
	}
	concurrency, err := IntFlag(r, "concurrency", 8)
	if err != nil {
		return SiteCheckOptions{}, err
	}
	pages, err := IntFlag(r, "pages", 4)
	if err != nil {
		return SiteCheckOptions{}, err
	}
	return SiteCheckOptions{Limit: limit, Concurrency: max(1, concurrency), MaxPages: pages}, nil
}

// RescanDue is the time before which a checked site is due again.
func RescanDue(days int) time.Time { return time.Now().Add(-time.Duration(days) * 24 * time.Hour) }

// CheckSites checks each site, saves the boards found and, unless dry, what
// each site showed in crawl.sites. Stops taking new sites once the run is
// stopped (those in hand finish). Returns the sites checked and how many had boards.
func CheckSites(ctx context.Context, r *Run, batches iter.Seq2[[]Target, error], opts SiteCheckOptions) (checked, withBoards int, err error) {
	client := fetch.New(fetch.Config{Gap: time.Second, Timeout: 15 * time.Second, Retries: 1, MaxBytes: careers.MaxPageBytes})
	var mu sync.Mutex
	for targets, err := range batches {
		if err != nil {
			return checked, withBoards, err
		}
		mu.Lock()
		room := opts.Limit - checked
		mu.Unlock()
		targets = targets[:min(len(targets), max(0, room))]
		err := pool(r, targets, opts.Concurrency, func(t Target) error {
			result := careers.Check(r.Stop, client, t.Domain, opts.MaxPages)
			// Cut short by a stop: what it read is partial, so the site stays due (boards it did find are real).
			if r.Stopped() {
				_, err := r.Save(ctx, result.Found)
				return err
			}
			mu.Lock()
			checked++
			if len(result.Found) > 0 {
				withBoards++
			}
			mu.Unlock()
			if _, err := r.Save(ctx, result.Found); err != nil {
				return err
			}
			if !r.Dry {
				if err := careers.RecordSite(ctx, t.Domain, nullable(t.EmployerID), result); err != nil {
					return err
				}
			}
			mu.Lock()
			if checked%100 == 0 {
				r.Logf("  %d sites checked, %d with boards", checked, withBoards)
			}
			mu.Unlock()
			return nil
		})
		if err != nil {
			return checked, withBoards, err
		}
		if checked >= opts.Limit || r.Stopped() {
			break
		}
	}
	r.Logf("  %d sites checked, %d with boards", checked, withBoards)
	return checked, withBoards, nil
}

// employerBatches are employers with a website not checked since due, a batch at a time (by id, so the list may grow meanwhile).
func employerBatches(ctx context.Context, due time.Time) iter.Seq2[[]Target, error] {
	return func(yield func([]Target, error) bool) {
		type row struct {
			ID      string `db:"id"`
			Website string `db:"website"`
		}
		after := ""
		for {
			var rows []row
			var err error
			const q = `
				select e.id::text as id, e.website from app.employers e
				left join crawl.sites s on s.domain = e.website
				where e.website is not null %s and (s.id is null or s.checked_at < ?)
				order by e.id limit ?`
			if after != "" {
				rows, err = db.Select[row](ctx, strings.Replace(q, "%s", "and e.id > ?::uuid", 1), after, due, siteBatch)
			} else {
				rows, err = db.Select[row](ctx, strings.Replace(q, "%s", "", 1), due, siteBatch)
			}
			if err != nil {
				yield(nil, err)
				return
			}
			if len(rows) == 0 {
				return
			}
			after = rows[len(rows)-1].ID
			targets := make([]Target, len(rows))
			for i, r := range rows {
				targets[i] = Target{Domain: r.Website, EmployerID: r.ID}
			}
			if !yield(targets, nil) {
				return
			}
		}
	}
}

// DomainBatches are the domains of a list not checked since due, with their employer when we know the website.
func DomainBatches(ctx context.Context, domains []string, due time.Time) iter.Seq2[[]Target, error] {
	return func(yield func([]Target, error) bool) {
		for i := 0; i < len(domains); i += siteBatch {
			chunk := domains[i:min(i+siteBatch, len(domains))]
			recent, err := db.Select[string](ctx, "select domain from crawl.sites where domain = any(?::text[]) and checked_at >= ?", pg.Strings(chunk), due)
			if err != nil {
				yield(nil, err)
				return
			}
			type known struct {
				ID      string `db:"id"`
				Website string `db:"website"`
			}
			employers, err := db.Select[known](ctx, "select id::text as id, website from app.employers where website = any(?::text[])", pg.Strings(chunk))
			if err != nil {
				yield(nil, err)
				return
			}
			skip := map[string]bool{}
			for _, d := range recent {
				skip[d] = true
			}
			employerOf := map[string]string{}
			for _, e := range employers {
				employerOf[e.Website] = e.ID
			}
			var targets []Target
			for _, d := range chunk {
				if !skip[d] {
					targets = append(targets, Target{Domain: d, EmployerID: employerOf[d]})
				}
			}
			if !yield(targets, nil) {
				return
			}
		}
	}
}

// CleanDomains is each line's bare domain, once, in order (comments, ATS hosts and shared hosts like linkedin.com dropped).
func CleanDomains(r *Run, from string, lines []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range lines {
		d := site.BareDomain(comment.ReplaceAllString(line, ""))
		if d != "" && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	r.Logf("%s: %d domains", from, len(out))
	return out
}

// pool runs fn over items, at most n at a time; takes no new item once the
// run is stopped. The first error stops new items too, and is returned.
func pool[T any](r *Run, items []T, n int, fn func(T) error) error {
	var (
		mu    sync.Mutex
		next  int
		first error
		wg    sync.WaitGroup
	)
	take := func() (T, bool) {
		mu.Lock()
		defer mu.Unlock()
		var zero T
		if next >= len(items) || r.Stopped() || first != nil {
			return zero, false
		}
		next++
		return items[next-1], true
	}
	for range min(n, len(items)) {
		wg.Go(func() {
			for {
				item, ok := take()
				if !ok {
					return
				}
				if err := fn(item); err != nil {
					mu.Lock()
					if first == nil {
						first = err
					}
					mu.Unlock()
					return
				}
			}
		})
	}
	wg.Wait()
	return first
}
