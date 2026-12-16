package sources

// iCIMS: each customer's board is its own host, {prefix}-{name}.icims.com
// (careers-gdms, uscareers-nyu, globalcareers-sas, global-nyu…: the prefix is
// the customer's choice, so the company id is the host's whole first label).
//
//	GET https://{id}.icims.com/sitemap.xml                       every open job's page
//	GET https://{id}.icims.com/jobs/{n}/{slug}/job?in_iframe=1   one job, with its schema.org JobPosting JSON-LD
//
// (in_iframe=1 is the page without the employer's frame around it.) Both paths
// are allowed by iCIMS's robots.txt, which only keeps crawlers off login,
// referral and candidate pages. A check fetches the page only for jobs we don't
// have yet (FetchNew). A closed job's page answers 410. A board can be closed
// to some countries (its pages redirect to /jobs/blocked, "not available from
// your current location"): such a check stops after a few pages, as a failure.
// A sitemap that isn't one (an error page) fails the check, and so does one
// where no job could be read but some were passed over (child sitemaps on
// another host, job pages whose address changed). A valid sitemap listing no
// job (an empty board's still lists /jobs/intro) is an empty board: its jobs
// close by the miss rule (CRAWL_CLOSE_AFTER_MISSES empty checks in a row),
// like any other board's.

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/ld"
)

const (
	// Every board is its own host, but all run on iCIMS's servers (one CloudFront address).
	icimsGap = time.Second
	// Boards checked at once, per crawler process; all share one gap (paced per domain).
	icimsMaxInFlight = 2
	// One page per new job: a check fetches at most this many (~3.5 minutes) and
	// leaves the rest for the next one, so a big board fills in over a few checks.
	icimsMaxDetails = 200
	// A sitemap lists at most 50,000 pages; an index, a few child sitemaps.
	icimsMaxListed        = 50_000
	icimsMaxChildSitemaps = 20
	// Pages in a row without a JobPosting, before any had one, that end a check: the board isn't showing us its jobs.
	icimsMaxEmptyFirst = 3
)

var (
	// A host label with the customer's prefix: "careers-gdms". iCIMS's own hosts (www, login, social…) have no hyphen.
	icimsID      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)+$`)
	icimsJobPath = regexp.MustCompile(`^/jobs/(\d{1,12})/([^/?#]+)/job/?$`)
	// Any job's page, whatever follows its number: one that fails icimsJobPath is a changed address.
	icimsJobLike = regexp.MustCompile(`^/jobs/\d+(/|$)`)
)

var icims = register(&Source{
	ID:          job.ICIMS,
	Gap:         icimsGap,
	MaxInFlight: icimsMaxInFlight,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey).
	PaceByDomain: true,
	Validate: func(company string) error {
		if len(company) > 63 || !icimsID.MatchString(company) {
			return fmt.Errorf("invalid iCIMS board (careers-name): %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		r, err := icimsFetchNew(ctx, h, company, IDs{}, 0)
		return r.Jobs, err
	},
	FetchNew: icimsFetchNew,
	NameOf: func(company string) string {
		// "careers-gdms" → "Gdms"; only used when no job names its employer.
		_, name, _ := strings.Cut(company, "-")
		if name == "" {
			return ""
		}
		return strings.ToUpper(name[:1]) + name[1:]
	},
})

func icimsFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	origin := "https://" + company + ".icims.com"
	listed, order, complete, err := icimsList(ctx, h, origin)
	if err != nil {
		return NewJobs{}, err
	}
	var out NewJobs
	var fresh []string
	for _, id := range order {
		if known.Has(id) {
			out.Unchanged = append(out.Unchanged, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	empty := 0
	take, more := DetailTurn(fresh, icimsMaxDetails, maxDetails)
	for _, id := range take {
		page := listed[id]
		html, err := h.Text(ctx, page+"?in_iframe=1", fetch.Gap(icimsGap), fetch.Header("Accept", "text/html"))
		if err != nil {
			if fail.Is404(err) {
				continue // closed between the sitemap and now: skip it
			}
			return NewJobs{}, err
		}
		if lds := ld.JobPostings(html); len(lds) > 0 {
			if j, ok := ld.FromJobPosting(lds[0], ld.Identity{Source: job.ICIMS, Company: company, Identifier: id, URL: page}); ok {
				out.Jobs = append(out.Jobs, j)
				continue
			}
		}
		if len(out.Jobs) == 0 {
			if empty++; empty >= icimsMaxEmptyFirst {
				return NewJobs{}, fmt.Errorf("iCIMS board shows no job data (blocked here?): %s", origin)
			}
		}
	}
	// Jobs past the detail budget are new (never stored), so a complete list
	// still says which stored jobs closed; More has the crawler come back for them soon.
	out.Partial, out.More = !complete, more
	return out, nil
}

// icimsList is every job in the board's sitemap: its id → its page (on the
// board's own host), the ids in sitemap order, and whether it was read whole.
func icimsList(ctx context.Context, h *fetch.Client, origin string) (map[string]string, []string, bool, error) {
	read := func(u string) (ld.Sitemap, error) {
		xml, err := h.Text(ctx, u, fetch.Gap(icimsGap), fetch.Header("Accept", "application/xml"))
		if err != nil {
			return ld.Sitemap{}, err
		}
		return ld.ParseSitemap(xml, icimsMaxListed)
	}
	top, err := read(origin + "/sitemap.xml")
	if err != nil {
		return nil, nil, false, err
	}
	complete := len(top.Pages)+len(top.Sitemaps) < icimsMaxListed
	pages := append([]ld.SitemapPage(nil), top.Pages...)
	// Only the board's own child sitemaps: anything else isn't this board.
	// skipped: what we passed over that may hold jobs (child sitemaps off this host, job-like pages we can't read).
	var children []string
	skipped := 0
	for _, s := range top.Sitemaps {
		if strings.HasPrefix(s, origin+"/") {
			children = append(children, s)
		} else {
			skipped++
		}
	}
	if len(children) > icimsMaxChildSitemaps {
		complete = false
		children = children[:icimsMaxChildSitemaps]
	}
	for _, child := range children {
		sm, err := read(child)
		if err != nil {
			return nil, nil, false, err
		}
		pages = append(pages, sm.Pages...)
	}
	listed := map[string]string{}
	var order []string
	for _, p := range pages {
		u, err := url.Parse(p.URL)
		if err != nil || u.Host == "" {
			continue
		}
		path := u.EscapedPath()
		m := icimsJobPath.FindStringSubmatch(path)
		if m != nil && strings.ToLower(u.Scheme+"://"+u.Host) == origin {
			if _, seen := listed[m[1]]; !seen {
				order = append(order, m[1])
			}
			listed[m[1]] = origin + "/jobs/" + m[1] + "/" + m[2] + "/job"
		} else if icimsJobLike.MatchString(path) {
			skipped++
		}
		if len(listed) >= icimsMaxListed {
			return listed, order, false, nil
		}
	}
	// No job read but some passed over: the sitemap changed shape (the jobs moved host, or their
	// address dropped /job). Reading that as an empty board would close every job. A sitemap with
	// only /jobs/intro and /jobs/search is a real empty board.
	if len(listed) == 0 && skipped > 0 {
		return nil, nil, false, fail.Shapef("iCIMS sitemap lists no job we can read (%d passed over): %s", skipped, origin)
	}
	return listed, order, complete, nil
}
