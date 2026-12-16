// Package careers is the careers-page check: a company website → its job
// boards. Read the homepage, then the pages that look like its careers page
// (links saying careers / jobs / join us; failing that, the pages its sitemap
// lists with such words), and pick up every board linked, framed or embedded there (shapes.CompaniesInText).
// What each site showed is kept in crawl.sites (RecordSite), so a site is
// looked at again only after a rescan period; boards found enter the watch
// list through Saver.
//
// Never guesses an address: every page asked for was linked from the homepage
// or listed in a sitemap the site's robots.txt names, so a site that has no
// careers page is never probed for one.
//
// Polite: robots.txt is honoured per host, at most maxPages pages per site
// after the homepage, a size cap per page, one request per host per gap (the
// fetch.Client's). Used by the enricher (one read serves both) and by the
// careers_page discovery way.
//
// A caller, per site due (crawl.sites.checked_at older than RescanDays, or none):
//
//	saver := &careers.Saver{FoundVia: "careers_page", IntervalMinutes: 720}
//	r := careers.Check(ctx, http, "example.com", 4)
//	if ctx.Err() == nil {
//		saver.Save(ctx, r.Found)
//		careers.RecordSite(ctx, "example.com", employerID, r)
//	}
package careers

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"go.laravel.com/db"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/shapes"
	"app/pg"
)

// RescanDays: a site recorded in crawl.sites is checked again after this many days.
const RescanDays = 30

// MaxPageBytes: some careers pages carry megabytes of inline script; past this a page is skipped.
const MaxPageBytes = 5 << 20

var (
	// A link to the careers page, by its words or its address (several languages).
	careersWords = regexp.MustCompile(`(?i)\b(careers?|jobs?|join[- ](us|our[- ]team|the[- ]team)|work[- ](with|for)[- ]us|we'?re[- ]hiring|hiring|vacanc(y|ies)|open[- ](positions|roles)|openings?|opportunit(y|ies)|karriere|stellen(angebote)?|jobb?s?|emplois?|carri[eè]res?|empleos?|trabaja|vagas|lavora[- ]con[- ]noi|vacatures|werken[- ]bij|praca|kariera)\b`)
	careersHost  = regexp.MustCompile(`^(careers?|jobs)\.`)
	link         = regexp.MustCompile(`(?i)<a\b[^>]*?\bhref\s*=\s*["']([^"'#][^"']*)["'][^>]*>([\s\S]*?)</a>`)
	tag          = regexp.MustCompile(`<[^>]*>`)
	spaces       = regexp.MustCompile(`\s+`)
	// A Teamtailor careers site (on any host) loads Teamtailor's careers-site
	// bundle and links its own job feed; the feed's host is the board's id.
	teamtailorSite = regexp.MustCompile(`(?i)teamtailor-cdn\.com/assets/careersite-`)
	teamtailorRSS  = regexp.MustCompile(`(?i)https://([a-z0-9.-]+)/jobs\.rss\b`)
)

// Home is a homepage as read, with its robots.txt (the enricher reads company
// facts and the icon from it).
type Home struct {
	URL    string
	HTML   string
	Robots fetch.Robots
}

// Checked is what one site showed.
type Checked struct {
	CareersURL string // "" when no page linked a board
	Found      []shapes.Found
	Pages      int
	Error      string // "" unless the site couldn't be read
	Home       *Home  // nil when the homepage couldn't be read
}

// Check reads the homepage, then careers-looking pages (at most maxPages; 0 =
// the homepage only), until one links a board. It never fails: a site it
// can't read says so in Error. When ctx ends, the result says less than the
// site would: don't record it.
func Check(ctx context.Context, http *fetch.Client, domain string, maxPages int) Checked {
	origin := "https://" + domain
	pages := 0
	robots, sitemaps, home, err := readHome(ctx, http, origin, &pages)
	if errors.Is(err, errRobotsHome) {
		return Checked{Pages: pages, Error: err.Error()}
	}
	if err != nil {
		// Some sites answer only on www.
		if strings.HasPrefix(domain, "www.") {
			return failed(err, pages)
		}
		origin = "https://www." + domain
		robots, sitemaps, home, err = readHome(ctx, http, origin, &pages)
		if errors.Is(err, errRobotsHome) {
			return Checked{Pages: pages, Error: err.Error()}
		}
		if err != nil {
			return failed(err, pages)
		}
	}

	homepage := &Home{URL: origin + "/", HTML: home, Robots: robots}
	if found := boardsOn(home); len(found) > 0 {
		return Checked{CareersURL: origin + "/", Found: found, Pages: pages, Home: homepage}
	}

	// The careers page often only links on to its openings: those links go first in line.
	// A homepage that links none: the careers pages the sitemap lists.
	queue := careersLinks(home, origin, domain)
	if len(queue) == 0 && maxPages > 0 {
		queue = sitemapLinks(ctx, http, sitemaps, domain, &pages)
	}
	tried := map[string]bool{origin + "/": true}
	// robots.txt is per host: a careers.acme.com link is checked against its own.
	robotsByOrigin := map[string]fetch.Robots{origin: robots}
	allowed := func(u *url.URL) bool {
		o := u.Scheme + "://" + u.Host
		r, seen := robotsByOrigin[o]
		if !seen {
			r, _ = http.FetchRobots(ctx, o) // unreadable: nil, so not allowed
			robotsByOrigin[o] = r
		}
		return r != nil && r(PathAndQuery(u))
	}
	lastError, readOne := "", false
	for fetched := 0; len(queue) > 0 && fetched < maxPages && ctx.Err() == nil; {
		next := queue[0]
		queue = queue[1:]
		if tried[next] {
			continue
		}
		tried[next] = true
		u, err := url.Parse(next)
		if err != nil || !allowed(u) {
			continue
		}
		fetched++
		pages++
		html, err := page(ctx, http, next)
		if err != nil {
			lastError = message(err)
			continue
		}
		readOne = true
		if found := boardsOn(html); len(found) > 0 {
			return Checked{CareersURL: next, Found: found, Pages: pages, Home: homepage}
		}
		var more []string
		for _, l := range careersLinks(html, origin, domain) {
			if !tried[l] {
				more = append(more, l)
			}
		}
		queue = append(more, queue...)
	}
	// Pages that read fine but link no board aren't an error; only a site we couldn't read is.
	out := Checked{Pages: pages, Home: homepage}
	if !readOne {
		out.Error = lastError
	}
	return out
}

var errRobotsHome = errors.New("robots.txt disallows /")

func readHome(ctx context.Context, http *fetch.Client, origin string, pages *int) (fetch.Robots, []string, string, error) {
	robots, sitemaps, err := http.FetchRobotsFile(ctx, origin)
	if err != nil {
		return nil, nil, "", err
	}
	if !robots("/") {
		return nil, nil, "", errRobotsHome
	}
	*pages++
	html, err := page(ctx, http, origin+"/")
	return robots, sitemaps, html, err
}

func page(ctx context.Context, http *fetch.Client, url string) (string, error) {
	return http.Text(ctx, url, fetch.Header("Accept", "text/html,application/xhtml+xml,*/*;q=0.5"))
}

func message(err error) string { return clip(err.Error(), 300) }

func failed(err error, pages int) Checked { return Checked{Pages: pages, Error: message(err)} }

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !isRuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

// PathAndQuery is what robots.txt rules match: the escaped path and its query.
func PathAndQuery(u *url.URL) string {
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return p
}

// boardsOn is every board a page links, frames or embeds; plus the page
// itself when it is a Teamtailor careers site.
func boardsOn(html string) []shapes.Found {
	found := shapes.CompaniesInText(html)
	if !teamtailorSite.MatchString(html) {
		return found
	}
	m := teamtailorRSS.FindStringSubmatch(html)
	if m == nil {
		return found
	}
	host := shapes.CleanCompany(job.Teamtailor, strings.ToLower(m[1]))
	if host == "" {
		return found
	}
	for _, f := range found {
		if f.Source == job.Teamtailor && f.Company == host {
			return found
		}
	}
	return append(found, shapes.Found{Source: job.Teamtailor, Company: host})
}

// careersLinks is the links on a page that look like the careers page (or
// its openings), on this site, best first.
func careersLinks(html, origin, domain string) []string {
	type ranked struct {
		url   string
		score float64
	}
	base, _ := url.Parse(origin + "/")
	var found []ranked
	for _, m := range link.FindAllStringSubmatch(html, -1) {
		ref, err := url.Parse(strings.TrimSpace(strings.ReplaceAll(m[1], "&amp;", "&")))
		if err != nil {
			continue
		}
		u := base.ResolveReference(ref)
		host := strings.ToLower(u.Hostname())
		if u.Scheme != "https" && u.Scheme != "http" {
			continue
		}
		if host != domain && !strings.HasSuffix(host, "."+domain) {
			continue // off-site boards are already picked up as boards
		}
		text := strings.TrimSpace(spaces.ReplaceAllString(tag.ReplaceAllString(m[2], " "), " "))
		byText := careersWords.MatchString(text)
		byPath := careersWords.MatchString(u.Path) || careersHost.MatchString(host)
		if !byText && !byPath {
			continue
		}
		u.Scheme, u.Host, u.Fragment = "https", strings.ToLower(u.Host), ""
		score := -float64(len(strings.Split(u.EscapedPath(), "/"))) * 0.01
		if byText {
			score += 2
		}
		if byPath {
			score++
		}
		found = append(found, ranked{u.String(), score})
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
	seen := map[string]bool{origin + "/": true}
	var out []string
	for _, r := range found {
		if !seen[r.url] {
			seen[r.url] = true
			out = append(out, r.url)
		}
	}
	return out
}

// RecordSite keeps what a site showed in crawl.sites (one row per domain).
// employerID may be nil; a known employer is never cleared.
func RecordSite(ctx context.Context, domain string, employerID *string, r Checked) error {
	keys := make(pg.Strings, len(r.Found))
	for i, f := range r.Found {
		keys[i] = f.Key()
	}
	_, err := db.Exec(ctx, `
		insert into crawl.sites (domain, employer_id, checked_at, careers_url, found, pages, error)
		values (?, ?::uuid, now(), ?, ?, ?, ?)
		on conflict (domain) do update set
			employer_id = coalesce(excluded.employer_id, crawl.sites.employer_id),
			checked_at = excluded.checked_at, careers_url = excluded.careers_url, found = excluded.found,
			pages = excluded.pages, error = excluded.error, updated_at = now()`,
		domain, employerID, orNil(r.CareersURL), keys, r.Pages, orNil(r.Error))
	return err
}

func orNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
