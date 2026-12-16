package discover

// ATSs' own public, cross-company listings: the directories they serve to
// anyone visiting their job search, without a login or a key, where
// robots.txt allows it.
// `ats_directory [--only smartrecruiters,workable] [--max-requests N] [careers_page flags for workable]`
//
// What was checked, per ATS (2026-12-08):
// - SmartRecruiters: USED. jobs.smartrecruiters.com (their public job search)
//   looks companies up by name: GET /sr-jobs/company-lookup?q=… → up to 100
//   {identifier, name}; the identifier is our company id. No robots.txt on that
//   host (404 = all allowed), no login or key. A full answer (100) is split by
//   adding one more character, until every answer is under the cap.
// - Workable: USED, indirectly. jobs.workable.com (public job search, robots.txt
//   doesn't disallow /api/) pages through every job: GET /api/v1/jobs?pageToken=…
//   (20 per page). Results name each company's website but never its
//   apply.workable.com slug, so each new website goes through the careers-page
//   check (careers_page.go), which finds the board its careers page links.
// - Lever (jobs.lever.co): no sitemap (404), no cross-company search. Skipped.
// - Ashby (jobs.ashbyhq.com): no sitemap (404), robots.txt disallows /api/. Skipped.
// - Greenhouse: boards / job-boards hosts have no sitemap; the cross-company
//   search (my.greenhouse.io) needs a sign-in. Skipped.
// - Teamtailor, Recruitee, Breezy: their sitemaps list only their own marketing
//   pages, no customer boards. Skipped.
// - Personio: www.personio.com / .de answer a bot challenge (Vercel checkpoint);
//   no public directory of {slug}.jobs.personio.*. Skipped.
// - Pinpoint: USED. app.pinpointhq.com's robots.txt disallows everything but
//   explicitly allows its Google sitemap index (/integrations/google/sitemap_index.xml),
//   which names one {slug}.pinpointhq.com/sitemap.xml per board (~1,100).
// - Gem: USED. www.gem.com/api/sitemap.xml (listed in www.gem.com's robots.txt,
//   which disallows only /trial/) names every jobs.gem.com/{slug} board and job
//   (~1,900 boards; closed ones read "_offboarded_…" and are dropped by the shape).
// - Dover: NOT USED, and no source. jobs.dover.com/feed/careers_sitemap lists
//   ~2,900 boards, but their jobs are only readable through app.dover.com/api/,
//   which robots.txt disallows for every agent (the board pages are an empty
//   app shell). Revisit if Dover publishes a feed robots.txt allows.
// - JOIN: USED. join.com/companies/sitemap.xml (named in robots.txt) lists every
//   company board, join.com/companies/{slug} (5,616 on 2026-12-08). The jobs
//   sitemap (sitemap-jobs-index.xml) answers a Cloudflare challenge: not used.
// - iCIMS: each customer is its own host; no cross-customer listing. Skipped
//   (Common Crawl and careers pages find *.icims.com boards).
// - Oracle Recruiting Cloud: every employer is its own host ({pod}.fa.*.oraclecloud.com);
//   a pod lists its own career sites (recruitingCESites) and has a sitemap of
//   its own pages, but nothing lists the pods. Skipped.
// - Rippling (ats.rippling.com): no sitemap (404), no cross-company search;
//   www.rippling.com's sitemap holds only its marketing pages. Skipped.

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/ld"
	"app/crawl/shapes"
	"app/crawl/site"
	"app/pg"
)

const sitemapMax = 50_000

var atsDirectoryWay = Way{
	Name:  ViaATSDirectory,
	About: "public cross-company listings: SmartRecruiters company lookup, Workable job search → careers pages, Pinpoint, Gem and JOIN sitemaps [--max-requests N per ATS, default 20000]",
	Run: func(ctx context.Context, r *Run) error {
		maxRequests, err := IntFlag(r, "max-requests", 20_000)
		if err != nil {
			return err
		}
		if r.wants(job.SmartRecruiters) {
			if _, _, err := SmartRecruiters(ctx, r, SrStart(), maxRequests, nil); err != nil {
				return err
			}
		}
		// Workable's websites may lead to any ATS, so --only limits what is saved, not whether it runs.
		if r.wants(job.Workable) {
			opts, err := SiteCheckFlags(r)
			if err != nil {
				return err
			}
			if _, err := Workable(ctx, r, &WorkableCursor{}, maxRequests, opts, nil); err != nil {
				return err
			}
		}
		return Sitemaps(ctx, r, maxRequests)
	},
}

// Sitemaps reads Pinpoint's, Gem's and JOIN's public sitemaps (those --only allows): read whole, a few requests each.
func Sitemaps(ctx context.Context, r *Run, maxRequests int) error {
	if r.wants(job.Pinpoint) {
		if err := sitemap(ctx, r, job.Pinpoint, "https://app.pinpointhq.com", "/integrations/google/sitemap_index.xml"); err != nil {
			return err
		}
	}
	if r.wants(job.Gem) {
		if err := sitemap(ctx, r, job.Gem, "https://www.gem.com", "/api/sitemap.xml"); err != nil {
			return err
		}
	}
	if r.wants(job.Join) {
		return joinSitemaps(ctx, r, maxRequests)
	}
	return nil
}

// ── Sitemaps (Pinpoint, Gem) ────────────────────────────────────────────────

func sitemapClient() *fetch.Client {
	return fetch.New(fetch.Config{Gap: time.Second, Timeout: 60 * time.Second, Retries: 3, MaxBytes: 32 << 20})
}

// sitemap reads one public sitemap (or sitemap index) whose URLs are boards or their pages: one request, robots.txt first.
func sitemap(ctx context.Context, r *Run, source job.ATS, origin, path string) error {
	client := sitemapClient()
	if r.Stopped() {
		return nil
	}
	robots, err := client.FetchRobots(r.Stop, origin)
	if err != nil {
		return err
	}
	if !robots(path) {
		r.Logf("  %s: robots.txt disallows %s, skipped", source, path)
		return nil
	}
	xml, err := client.Text(r.Stop, origin+path, fetch.Header("Accept", "application/xml, text/xml, */*;q=0.5"))
	if err != nil {
		r.Warnf("  %s: sitemap skipped (%v)", source, err)
		return nil
	}
	m, err := ld.ParseSitemap(xml, sitemapMax)
	if err != nil {
		r.Warnf("  %s: sitemap skipped (%v)", source, err)
		return nil
	}
	// Pinpoint's is an index naming each board's own sitemap; Gem's lists the boards' pages.
	urls := slices.Clone(m.Sitemaps)
	for _, p := range m.Pages {
		urls = append(urls, p.URL)
	}
	byKey := map[string]int{}
	var found []shapes.Found
	for _, u := range urls {
		if f, ok := shapes.CompanyFromURL(u); ok && f.Source == source {
			if i, dup := byKey[f.Key()]; dup {
				found[i] = f
				continue
			}
			byKey[f.Key()] = len(found)
			found = append(found, f)
		}
	}
	if _, err := r.Save(ctx, found); err != nil {
		return err
	}
	r.Logf("  %s: %d sitemap URLs, %d boards", source, len(urls), len(found))
	return nil
}

// ── SmartRecruiters ─────────────────────────────────────────────────────────

const (
	srOrigin = "https://jobs.smartrecruiters.com"
	srCap    = 100
	// Past this many characters a full answer is mostly one common word; stop splitting.
	srMaxDepth = 5
	// The lookup is down or refusing us: stop and try again another time.
	srMaxFailures = 5
)

var srChars = strings.Split("abcdefghijklmnopqrstuvwxyz0123456789", "")

// SrFrontier is the lookups still to ask. A full answer (100) hides more
// companies, so its prefix is split into 36 longer ones: Hot when that answer
// held companies new to us (asked first, most new first), else Cold (a stack,
// so the walk goes deep in one branch: fresh prefixes sooner than a
// breadth-first sweep of ones asked before). So a capped walk, the CLI's too,
// is not breadth first: on a database that already has most companies it may
// not reach every first letter. Kept between scheduled runs, so a run carries
// on where the last stopped; empty = the walk is done.
type SrFrontier struct {
	Hot  []HotPrefix `json:"hot"`
	Cold []string    `json:"cold"`
}

// HotPrefix is a prefix to ask and how many new companies its parent's answer held; stored as [q, n] like the TypeScript walk's.
type HotPrefix struct {
	Q        string
	NewFound int
}

func (h HotPrefix) MarshalJSON() ([]byte, error) { return json.Marshal([]any{h.Q, h.NewFound}) }

func (h *HotPrefix) UnmarshalJSON(b []byte) error {
	var pair []json.RawMessage
	if err := json.Unmarshal(b, &pair); err != nil {
		return err
	}
	if len(pair) != 2 {
		return fmt.Errorf("hot prefix: want [q, n], got %s", b)
	}
	if err := json.Unmarshal(pair[0], &h.Q); err != nil {
		return err
	}
	return json.Unmarshal(pair[1], &h.NewFound)
}

// SrStart is a walk from the top: every one-character prefix.
func SrStart() *SrFrontier {
	cold := slices.Clone(srChars)
	slices.Reverse(cold)
	return &SrFrontier{Hot: []HotPrefix{}, Cold: cold}
}

// Done says the walk is over.
func (f *SrFrontier) Done() bool { return len(f.Hot) == 0 && len(f.Cold) == 0 }

// SmartRecruiters asks lookups from frontier (changed in place) until it is
// empty, the budget is spent or the run is stopped. onProgress hears it
// every 100 answered lookups. Returns the lookups made, and the refusal that
// stopped it, if one did ("" = none).
func SmartRecruiters(ctx context.Context, r *Run, frontier *SrFrontier, maxRequests int, onProgress func() error) (requests int, refusal string, err error) {
	client := fetch.New(fetch.Config{Gap: time.Second, Timeout: 30 * time.Second, Retries: 3})
	robots, err := client.FetchRobots(r.Stop, srOrigin)
	if err != nil {
		return 0, "", err
	}
	if !robots("/sr-jobs/company-lookup?q=a") {
		r.Logf("  smartrecruiters: robots.txt disallows the lookup, skipped")
		return 0, "robots.txt disallows the lookup", nil
	}
	full, added, failedInARow, answered := 0, 0, 0, 0
	for !frontier.Done() && requests < maxRequests && !r.Stopped() {
		var q string
		if len(frontier.Hot) > 0 {
			q = frontier.Hot[0].Q
			frontier.Hot = frontier.Hot[1:]
		} else {
			q = frontier.Cold[len(frontier.Cold)-1]
			frontier.Cold = frontier.Cold[:len(frontier.Cold)-1]
		}
		var answer struct {
			Results []struct {
				Identifier string `json:"identifier"`
			} `json:"results"`
		}
		lookupErr := client.JSON(r.Stop, srOrigin+"/sr-jobs/company-lookup?q="+url.QueryEscape(q), &answer)
		requests++
		if lookupErr != nil {
			// Cut short by a stop: asked first next time.
			if r.Stopped() {
				frontier.Cold = append(frontier.Cold, q)
				break
			}
			// Not lost: back to the bottom of the stack, asked again after everything else.
			frontier.Cold = append([]string{q}, frontier.Cold...)
			r.Warnf("  smartrecruiters q=%s: failed (%v)", q, lookupErr)
			if failedInARow++; failedInARow >= srMaxFailures {
				r.Warnf("  smartrecruiters: %d lookups failed in a row, stopped", failedInARow)
				refusal = fmt.Sprintf("%d lookups failed in a row: %v", failedInARow, lookupErr)
				break
			}
			continue
		}
		failedInARow = 0
		answered++
		var found []shapes.Found
		for _, res := range answer.Results {
			if c := shapes.CleanCompany(job.SmartRecruiters, res.Identifier); c != "" {
				found = append(found, shapes.Found{Source: job.SmartRecruiters, Company: c})
			}
		}
		fresh, err := r.Save(ctx, found)
		if err != nil {
			return requests, refusal, err
		}
		added += fresh
		if len(answer.Results) >= srCap && len(q) < srMaxDepth {
			full++
			if fresh > 0 {
				for _, c := range srChars {
					frontier.Hot = append(frontier.Hot, HotPrefix{q + c, fresh})
				}
				// Most new first; a stable sort keeps equal ones in the order asked.
				sort.SliceStable(frontier.Hot, func(i, j int) bool { return frontier.Hot[i].NewFound > frontier.Hot[j].NewFound })
			} else {
				for i := len(srChars) - 1; i >= 0; i-- {
					frontier.Cold = append(frontier.Cold, q+srChars[i])
				}
			}
		}
		if answered%100 == 0 {
			r.Logf("  smartrecruiters: %d lookups, %d new, %d hot + %d cold to go", requests, added, len(frontier.Hot), len(frontier.Cold))
			if onProgress != nil {
				if err := onProgress(); err != nil {
					return requests, refusal, err
				}
			}
		}
	}
	r.Logf("  smartrecruiters: %d lookups (%d full, split further), %d new, %d hot + %d cold left unasked", requests, full, added, len(frontier.Hot), len(frontier.Cold))
	return requests, refusal, nil
}

// ── Workable ────────────────────────────────────────────────────────────────

const workableOrigin = "https://jobs.workable.com"

type workablePage struct {
	NextPageToken string `json:"nextPageToken"`
	Jobs          []struct {
		Company *struct {
			Website *string `json:"website"`
		} `json:"company"`
	} `json:"jobs"`
}

// WorkableCursor is where a Workable job-search walk got to: the next page's token ("" = the first page).
type WorkableCursor struct {
	Token string `json:"token,omitempty"`
}

// WorkableWalk is how one walk went.
type WorkableWalk struct {
	Pages int
	Ended bool
	// Refusal is what stopped it, if a page was refused ("" = none).
	Refusal string
}

// Workable pages through Workable's job search from cursor (changed in place
// as pages are done) and checks the careers pages of the websites it names.
// Stops at maxPages, at the end (cursor.Token cleared), when the run is
// stopped, or on a refused page (429 or any other failure: cursor kept, so
// the next run asks that page again).
func Workable(ctx context.Context, r *Run, cursor *WorkableCursor, maxPages int, sites SiteCheckOptions, onProgress func() error) (WorkableWalk, error) {
	client := fetch.New(fetch.Config{Gap: time.Second, Timeout: 30 * time.Second, Retries: 3})
	robots, err := client.FetchRobots(r.Stop, workableOrigin)
	if err != nil {
		return WorkableWalk{}, err
	}
	if !robots("/api/v1/jobs?query=") {
		r.Logf("  workable: robots.txt disallows the job search, skipped")
		return WorkableWalk{Ended: true}, nil
	}
	walk := WorkableWalk{}
	_, _, err = CheckSites(ctx, r, workableSites(ctx, r, client, cursor, maxPages, onProgress, &walk), sites)
	return walk, err
}

// workableSites are company websites from Workable's job search, a page at a
// time, minus those already checked or already an employer of ours.
// cursor.Token moves on only once the sites of the pages before it have been checked.
func workableSites(ctx context.Context, r *Run, client *fetch.Client, cursor *WorkableCursor, maxPages int, onProgress func() error, walk *WorkableWalk) iter.Seq2[[]Target, error] {
	return func(yield func([]Target, error) bool) {
		seen := map[string]bool{}
		// Hand sites over in batches, so the checks run side by side (a search page names only a few).
		var pending []Target
		token := cursor.Token
		// handOver yields the pending sites; false = stop (the consumer is done, or a checkpoint failed).
		handOver := func() bool {
			if len(pending) > 0 {
				if !yield(pending, nil) {
					return false
				}
			}
			pending = nil
			// The batch is checked: the walk may now resume after it.
			cursor.Token = token
			if onProgress != nil {
				if err := onProgress(); err != nil {
					yield(nil, err)
					return false
				}
			}
			return true
		}
		for walk.Pages < maxPages && !r.Stopped() {
			u := workableOrigin + "/api/v1/jobs?query=&location="
			if token != "" {
				u += "&pageToken=" + url.QueryEscape(token)
			}
			var page workablePage
			if err := client.JSON(r.Stop, u, &page); err != nil {
				if r.Stopped() {
					break // a stop, not a failure: that page again next run
				}
				walk.Refusal = fmt.Sprintf("workable page after %d: %v", walk.Pages, err)
				// A kept token the search no longer takes (it isn't busy, it says no): start over next run.
				status := fail.Status(err)
				refused := fail.Is404(err) || (status != 0 && status != 429 && status < 500)
				if refused && walk.Pages == 0 && token != "" {
					token = ""
					walk.Refusal += "; the saved page token was refused, the next run starts from the first page"
				}
				r.Warnf("  %s; stopped", walk.Refusal)
				break
			}
			walk.Pages++
			var domains []string
			for _, j := range page.Jobs {
				if j.Company == nil || j.Company.Website == nil {
					continue
				}
				if d := site.WebsiteFrom(*j.Company.Website); d != "" && !seen[d] {
					seen[d] = true
					domains = append(domains, d)
				}
			}
			if len(domains) > 0 {
				// A site already looked at, or an employer we already crawl, has nothing new to say here.
				checked, err := db.Select[string](ctx, "select domain from crawl.sites where domain = any(?::text[])", pg.Strings(domains))
				if err != nil {
					yield(nil, err)
					return
				}
				known, err := db.Select[string](ctx, "select website from app.employers where website = any(?::text[])", pg.Strings(domains))
				if err != nil {
					yield(nil, err)
					return
				}
				skip := map[string]bool{}
				for _, d := range append(checked, known...) {
					skip[d] = true
				}
				for _, d := range domains {
					if !skip[d] {
						pending = append(pending, Target{Domain: d})
					}
				}
			}
			if walk.Pages%100 == 0 {
				r.Logf("  workable: %d search pages, %d websites", walk.Pages, len(seen))
			}
			token = page.NextPageToken
			if token == "" || len(page.Jobs) == 0 {
				walk.Ended = true
				token = ""
				break
			}
			if len(pending) >= 100 && !handOver() {
				return
			}
		}
		if !handOver() {
			return
		}
		end := ""
		if walk.Ended {
			end = ", reached the end"
		}
		r.Logf("  workable: %d search pages, %d websites%s", walk.Pages, len(seen), end)
	}
}

// ── JOIN ────────────────────────────────────────────────────────────────────

const (
	joinOrigin  = "https://join.com"
	joinSitemap = "/companies/sitemap.xml"
)

func joinSitemaps(ctx context.Context, r *Run, maxRequests int) error {
	// The sitemap is ~1 MB for ~5,600 companies; a few times that is the most we read.
	client := sitemapClient()
	if r.Stopped() {
		return nil
	}
	robots, err := client.FetchRobots(r.Stop, joinOrigin)
	if err != nil {
		return err
	}
	if !robots(joinSitemap) {
		r.Logf("  join: robots.txt disallows the company sitemap, skipped")
		return nil
	}
	// An index names more sitemaps: read those on join.com's own companies path, robots allowing.
	queue := []string{joinOrigin + joinSitemap}
	seen := map[string]bool{queue[0]: true}
	requests, listed := 0, 0
	for len(queue) > 0 && requests < maxRequests && !r.Stopped() {
		u := queue[0]
		queue = queue[1:]
		text, err := client.Text(r.Stop, u, fetch.Header("Accept", "application/xml"))
		requests++
		var m ld.Sitemap
		if err == nil {
			m, err = ld.ParseSitemap(text, sitemapMax)
		}
		if err != nil {
			r.Warnf("  join %s: skipped (%v)", u, err)
			continue
		}
		for _, child := range m.Sitemaps {
			if !strings.HasPrefix(child, joinOrigin+"/companies/") {
				continue
			}
			if path := strings.TrimPrefix(child, joinOrigin); robots(path) && !seen[child] {
				queue = append(queue, child)
				seen[child] = true
			}
		}
		var found []shapes.Found
		for _, p := range m.Pages {
			if f, ok := shapes.CompanyFromURL(p.URL); ok && f.Source == job.Join {
				found = append(found, f)
			}
		}
		listed += len(found)
		if _, err := r.Save(ctx, found); err != nil {
			return err
		}
	}
	plural := "s"
	if requests == 1 {
		plural = ""
	}
	r.Logf("  join: %d company boards in %d sitemap%s", listed, requests, plural)
	return nil
}
