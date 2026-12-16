package sources

// JOIN (join.com): every company's board is a page on join.com, server-rendered
// with its data in a JSON island, five jobs a page; each job's page carries a
// schema.org JobPosting JSON-LD.
//
//	GET https://join.com/companies/{slug}?page=N      the board (pageData.jobs: items + pagination)
//	GET https://join.com/companies/{slug}/{n}-{title}  one job (JSON-LD, plus the island's workplace type)
//
// robots.txt allows both (it only disallows /*/lp/). A check fetches the page
// only for jobs we don't have yet (FetchNew). The company id is the slug.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/ld"
	"app/crawl/text"
)

const (
	// One host for every company.
	joinGap = time.Second
	// Every board shares that host: past two at once they only queue on its gap (per crawler process).
	joinMaxInFlight = 2
	// Five jobs a page.
	joinPageSize = 5
	// A sanity cap on a board's pages (1,000 jobs).
	joinMaxPages = 200
	// One page per new job: a check fetches at most this many and leaves the rest for the next one.
	joinMaxDetails = 200
)

var (
	// Slugs are lowercase; links written by hand may not be (discovery lowercases them after this check).
	joinSlug = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9-]{0,99}$`)
	// "16995517-ai-and-data-governance-specialist-f-m-d": the job's number, then its title.
	joinIDParam = regexp.MustCompile(`^(\d{1,12})(-[^/?#\s]{0,300})?$`)
	joinIsland  = regexp.MustCompile(`(?s)<script type="application/json" id="island-page-data">(.*?)</script>`)
	joinHost    = regexp.MustCompile(`(?i)(^|\.)join\.com$`)
)

var joinSource = register(&Source{
	ID:          job.Join,
	Gap:         joinGap,
	MaxInFlight: joinMaxInFlight,
	Validate: func(company string) error {
		if !joinSlug.MatchString(company) {
			return fmt.Errorf("invalid JOIN company slug: %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		got, err := joinFetchNew(ctx, h, company, IDs{}, 0)
		return got.Jobs, err
	},
	FetchNew: joinFetchNew,
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, wanted Known) ([]string, bool, error) {
		l, err := joinList(ctx, h, joinBoard(company), wanted)
		if err != nil {
			return nil, false, err
		}
		return l.ids, !l.complete, nil
	},
})

func joinBoard(company string) string { return "https://join.com/companies/" + company }

// joinListed is one job as the board lists it.
type joinListed struct {
	IDParam       string `json:"idParam"`
	WorkplaceType string `json:"workplaceType"`
}

type joinPagination struct {
	PageCount *float64 `json:"pageCount"`
	PageSize  *float64 `json:"pageSize"`
	PerPage   *float64 `json:"perPage"`
}

// joinPageData is the page's JSON island: a board page has jobs, a job page has job.
type joinPageData struct {
	PageData struct {
		Jobs *struct {
			Items      json.RawMessage `json:"items"`
			Pagination *joinPagination `json:"pagination"`
		} `json:"jobs"`
		Job *struct {
			WorkplaceType *string `json:"workplaceType"`
			Category      *struct {
				Name string `json:"name"`
			} `json:"category"`
		} `json:"job"`
	} `json:"pageData"`
}

func joinFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	board := joinBoard(company)
	l, err := joinList(ctx, h, board, nil)
	if err != nil {
		return NewJobs{}, err
	}
	var unchanged, fresh []string
	for _, id := range l.ids {
		if known.Has(id) {
			unchanged = append(unchanged, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	take, more := DetailTurn(fresh, joinMaxDetails, maxDetails)
	var jobs []job.Posting
	for _, id := range take {
		listed := l.byID[id]
		p, ok, err := joinDetail(ctx, h, board, company, id, listed)
		if err != nil {
			return NewJobs{}, err
		}
		if ok {
			jobs = append(jobs, p)
		}
	}
	// Jobs past joinMaxDetails are new (never stored), so a complete list still
	// says which stored jobs closed; More has the crawler come back for them soon.
	return NewJobs{Jobs: jobs, Unchanged: unchanged, Partial: !l.complete, More: more}, nil
}

// joinDetail reads one job's page; ok is false when it closed between the list and now, or shows no job.
func joinDetail(ctx context.Context, h *fetch.Client, board, company, id string, listed joinListed) (job.Posting, bool, error) {
	pageURL := board + "/" + url.PathEscape(listed.IDParam)
	page, err := h.Text(ctx, pageURL, fetch.Gap(joinGap), fetch.Header("Accept", "text/html"))
	if err != nil {
		if fail.Is404(err) {
			return job.Posting{}, false, nil // closed between the list and now: skip it
		}
		return job.Posting{}, false, err
	}
	found := ld.JobPostings(page)
	if len(found) == 0 {
		return job.Posting{}, false, nil
	}
	// A job posted again redirects to its new id; the page's own address is the one to keep.
	own := text.Str(found[0]["url"])
	if !strings.HasPrefix(own, board+"/") {
		own = pageURL
	}
	p, ok := ld.FromJobPosting(found[0], ld.Identity{Source: job.Join, Company: company, Identifier: id, URL: own})
	if !ok {
		return job.Posting{}, false, nil
	}
	detail := joinIslandOf(page).PageData.Job
	if p.WorkplaceType == "" {
		// The JSON-LD says only "remote"; JOIN's own field also says hybrid or on-site.
		said := listed.WorkplaceType
		if detail != nil && detail.WorkplaceType != nil {
			said = *detail.WorkplaceType
		}
		p.WorkplaceType = joinWorkplace(said)
	}
	if p.OccupationalCategory == "" && detail != nil && detail.Category != nil {
		p.OccupationalCategory = strings.TrimSpace(detail.Category.Name)
	}
	// JOIN's hiringOrganization.url is its own board page, not the employer's website.
	p.HiringOrganization.SameAs = joinNotJoin(p.HiringOrganization.SameAs)
	return p, true, nil
}

// joinListing is every job on a board by id, in the board's order.
type joinListing struct {
	ids      []string
	byID     map[string]joinListed
	complete bool
}

// joinList reads every job on the board, by id (the number its address starts
// with), page by page. The order isn't fixed between requests, so a big board
// can miss a job now and then: complete only when the last page
// (pagination.pageCount) was read and no id came twice (a job pulled up a page
// by one closing would show up twice or not at all). pagination.total can't
// tell: it counts jobs the board doesn't list (4 against 3 listed on one
// page). Without pagination there is no knowing where the list ends: read
// while pages are full, never complete. With wanted, it stops once every one
// of those ids was seen (not complete).
func joinList(ctx context.Context, h *fetch.Client, board string, wanted Known) (joinListing, error) {
	l := joinListing{byID: map[string]joinListed{}}
	missing := joinMissing(wanted)
	repeated, reachedLast := false, false
	for page := 1; page <= joinMaxPages; page++ {
		pageURL := board
		if page > 1 {
			pageURL = fmt.Sprintf("%s?page=%d", board, page)
		}
		html, err := h.Text(ctx, pageURL, fetch.Gap(joinGap), fetch.Header("Accept", "text/html"))
		if err != nil {
			return joinListing{}, err
		}
		jobs := joinIslandOf(html).PageData.Jobs
		// No island or no list: the page changed shape. Saying "complete" here would close every job.
		if jobs == nil {
			return joinListing{}, fail.Shapef("JOIN board without its job list: %s", board)
		}
		items, err := text.List[joinListed](jobs.Items, "JOIN board job list "+board)
		if err != nil {
			return joinListing{}, err
		}
		before := len(l.ids)
		for _, j := range items {
			m := joinIDParam.FindStringSubmatch(j.IDParam)
			if m == nil {
				continue
			}
			id := m[1]
			if _, dup := l.byID[id]; dup {
				repeated = true
			} else {
				l.ids = append(l.ids, id)
			}
			l.byID[id] = j
			delete(missing, id)
		}
		// The audit asks about a few ids: once each was seen, the pages after can't change its answer.
		if missing != nil && len(missing) == 0 {
			break
		}
		p := jobs.Pagination
		if p == nil || p.PageCount == nil {
			// A short page ends the list; so does one with nothing new (a board that ignores ?page).
			size := float64(joinPageSize)
			if p != nil && p.PageSize != nil {
				size = *p.PageSize
			} else if p != nil && p.PerPage != nil {
				size = *p.PerPage
			}
			if float64(len(items)) < size || len(l.ids) == before {
				break
			}
			continue
		}
		if float64(page) >= *p.PageCount {
			reachedLast = true
			break
		}
	}
	l.complete = reachedLast && !repeated
	return l, nil
}

// joinMissing is the wanted ids still to be seen; nil (never stop early)
// without wanted, or for a Known that can't list its ids (only IDs can).
func joinMissing(wanted Known) map[string]bool {
	ids, ok := wanted.(IDs)
	if !ok {
		return nil
	}
	missing := map[string]bool{}
	for id, want := range ids {
		if want {
			missing[id] = true
		}
	}
	return missing
}

// joinIslandOf is the page's JSON island; empty when it has none or it isn't JSON.
func joinIslandOf(html string) joinPageData {
	var d joinPageData
	if m := joinIsland.FindStringSubmatch(html); m != nil {
		if json.Unmarshal([]byte(m[1]), &d) != nil {
			return joinPageData{}
		}
	}
	return d
}

func joinWorkplace(v string) job.WorkplaceType {
	switch w := job.WorkplaceType(v); w {
	case job.Remote, job.Hybrid, job.Onsite:
		return w
	}
	return ""
}

// joinNotJoin drops a URL on join.com (or one that isn't a URL).
func joinNotJoin(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || joinHost.MatchString(u.Hostname()) {
		return ""
	}
	return raw
}
