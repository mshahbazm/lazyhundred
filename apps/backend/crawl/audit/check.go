package audit

// The live reads behind one audited board: the ATS's own list through the
// crawler's source (only the list: whether each sampled job is on it), or for
// an ATS whose job record says open or gone (raw.go decidesOpen: Workday)
// that record; each sampled job's page and apply link; and for an ATS without
// usable page markup its raw job fields (raw.go). All through crawl/fetch,
// paced per host.

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/ld"
	"app/crawl/sources"
)

// SampledJob is one sampled job, as we store it.
type SampledJob struct {
	ID             string
	FeedID         string
	Source         job.ATS
	Slug           string
	Identifier     string
	Sample         Sample
	Title          string
	URL            string
	ApplyURL       string // "": none
	Locations      []job.Place
	WorkplaceType  job.WorkplaceType
	SalaryMin      float64 // 0: none
	SalaryMax      float64
	SalaryCurrency string
	SalaryUnit     job.SalaryUnit
	ValidThrough   *time.Time
}

// BoardSample is one board's sampled jobs, and every identifier we hold for it.
type BoardSample struct {
	FeedID string
	Source job.ATS
	Slug   string
	Known  []string
	Jobs   []SampledJob
}

// JobResult is one judged job.
type JobResult struct {
	Job     SampledJob
	Verdict Verdict
	Fields  []Field
	Detail  Detail
}

// Stopped says the run stopped mid-board (its request cap, or the run giving
// up): that board is left out, not counted as a failure.
type Stopped struct{ Reason string }

func (e *Stopped) Error() string { return "audit stopped: " + e.Reason }

// stops says err ends the board (the cap, the run stopping, or the process shutting down) rather than failing a read.
func stops(err error) bool {
	var s *Stopped
	return errors.As(err, &s) || fail.Stopped(err)
}

const (
	// Pages are asked at most this often per host (the ATS's own gap when it is longer).
	pageGap = time.Second
	// Of a page only its start is read: the answer and where it landed decide its state, and a
	// JobPosting comes early (an inline-script giant: a 7 MB Recruitee page has it at 55 KB, 2026-12-09).
	pageHeadBytes = 3_000_000
)

// checkBoard is every sampled job of one board, judged. Its error is only a
// stop (stops): anything else that goes wrong is the jobs' unreachable.
func checkBoard(ctx context.Context, b BoardSample, h *fetch.Client, now time.Time) ([]JobResult, error) {
	src, err := sources.For(b.Source)
	if err == nil {
		// An ATS that gives each company its own subdomain is paced per domain, as the crawler does (list, pages, raw reads).
		if src.PaceByDomain {
			h = h.ByDomain()
		}
		var out []JobResult
		out, err = judgeBoard(ctx, b, src, h, now)
		if err == nil || stops(err) {
			return out, err
		}
	}
	d := Detail{ATS: ATSError, ATSError: "audit failed on this board: " + errorText(err)}
	out := make([]JobResult, len(b.Jobs))
	for i, j := range b.Jobs {
		out[i] = JobResult{Job: j, Verdict: VerdictUnreachable, Detail: d}
	}
	return out, nil
}

func judgeBoard(ctx context.Context, b BoardSample, src *sources.Source, h *fetch.Client, now time.Time) ([]JobResult, error) {
	raw := rawReaders[b.Source]
	// An ATS whose job record says open or gone is asked per job; any other, by its list.
	var listed *listRead
	if raw == nil || !raw.decidesOpen {
		l, err := readList(ctx, b, src, h)
		if err != nil {
			return nil, err
		}
		listed = &l
	}
	gap := max(pageGap, src.Gap)
	out := make([]JobResult, 0, len(b.Jobs))
	for _, j := range b.Jobs {
		refs := map[FactRef]Facts{}
		var d Detail
		if listed != nil {
			d = Detail{ATS: listed.state(j.Identifier), ATSError: listed.err}
		} else {
			var err error
			if d, err = readRecord(ctx, j, raw, h, refs); err != nil {
				return nil, err
			}
		}
		if j.Sample == SampleOpen && j.ValidThrough != nil && j.ValidThrough.Before(now) {
			d.Expired = true
		}
		// Read for closed jobs too: how this ATS's pages behave once a job is gone (crawl:stats shows it).
		page, err := readPage(ctx, j.URL, j.Identifier, h, gap)
		if err != nil {
			return nil, err
		}
		d.Page, d.PageURL, d.PageError = page.state, page.url, page.err
		if j.Sample == SampleOpen && d.ATS == ATSListed {
			if j.ApplyURL != "" && urlKey(j.ApplyURL) != urlKey(j.URL) {
				apply, err := readPage(ctx, j.ApplyURL, j.Identifier, h, gap)
				if err != nil {
					return nil, err
				}
				d.Apply, d.ApplyLandedURL, d.ApplyError = apply.state, apply.url, apply.err
			}
			if page.html != "" {
				if own, ok := ownPosting(page.html, j); ok {
					if p, ok := ld.FromJobPosting(own, ld.Identity{Source: j.Source, Company: j.Slug, Identifier: j.Identifier, URL: j.URL}); ok {
						f := Facts{Title: p.Title, Countries: CountriesOf(p.JobLocation), Workplace: p.WorkplaceType, Pay: p.BaseSalary}
						if pageBoilerplate[j.Source][FieldWorkplace] {
							f.Workplace = ""
						}
						refs[RefPage] = f
					}
				}
			}
			if raw != nil && !raw.decidesOpen {
				got, err := raw.read(ctx, j, h)
				switch {
				case err == nil:
					refs[RefATSRaw] = independentFacts(got.facts, raw)
					d.Raw = got.fields
				case stops(err):
					return nil, err
				default:
					d.RawError = errorText(err)
				}
			}
		}
		v, fields, d := judge(j.Sample, d, factsOfRow(j), refs)
		out = append(out, JobResult{Job: j, Verdict: v, Fields: fields, Detail: d})
	}
	return out, nil
}

// pageBoilerplate are page markup fields an ATS fills the same on every job,
// so they say nothing about the job: Workday's JobPosting says TELECOMMUTE on
// every page, its record On-site, Hybrid or Remote (23 of 23 sampled, 2026-12-09).
var pageBoilerplate = map[job.ATS]map[Field]bool{job.Workday: {FieldWorkplace: true}}

// readRecord is open or gone from the job's own record (rawReader.decidesOpen): a 404 is gone; its facts go to refs.
func readRecord(ctx context.Context, j SampledJob, raw *rawReader, h *fetch.Client, refs map[FactRef]Facts) (Detail, error) {
	got, err := raw.read(ctx, j, h)
	switch {
	case err == nil:
		refs[RefATSRaw] = independentFacts(got.facts, raw)
		return Detail{ATS: ATSListed, ATSBy: "record", Raw: got.fields}, nil
	case stops(err):
		return Detail{}, err
	case fail.Is404(err):
		return Detail{ATS: ATSNotListed, ATSBy: "record"}, nil
	}
	return Detail{ATS: ATSError, ATSBy: "record", ATSError: errorText(err)}, nil
}

type listRead struct {
	ids     map[string]bool
	partial bool
	all     string // set: every job reads as this (the board gone, or an error)
	err     string
}

func (l listRead) state(id string) string {
	switch {
	case l.all != "":
		return l.all
	case l.ids[id]:
		return ATSListed
	case l.partial:
		return ATSPartial
	}
	return ATSNotListed
}

// readList is which jobs the ATS lists now, from the list's ids alone. A
// per-job source (Source.FetchNew) is told every id is known
// (sources.KnownExcept), so it fetches no job in full and names each listed
// one in Unchanged. Its error is only a stop.
func readList(ctx context.Context, b BoardSample, src *sources.Source, h *fetch.Client) (listRead, error) {
	ids, partial, err := listIDs(ctx, b, src, h)
	switch {
	case err == nil:
		set := make(map[string]bool, len(ids))
		for _, id := range ids {
			set[id] = true
		}
		return listRead{ids: set, partial: partial}, nil
	case stops(err):
		return listRead{}, err
	case fail.Is404(err):
		// A 404 on the board: gone from this ATS (closed, or moved to another).
		return listRead{all: ATSBoardGone, err: err.Error()}, nil
	}
	// Anything else: we can't say.
	return listRead{all: ATSError, err: errorText(err)}, nil
}

func listIDs(ctx context.Context, b BoardSample, src *sources.Source, h *fetch.Client) ([]string, bool, error) {
	if err := src.Validate(b.Slug); err != nil {
		return nil, false, err
	}
	switch {
	case src.ListIDs != nil:
		wanted := sources.IDs{}
		for _, j := range b.Jobs {
			wanted[j.Identifier] = true
		}
		return src.ListIDs(ctx, h, b.Slug, wanted)
	case src.FetchNew != nil:
		r, err := src.FetchNew(ctx, h, b.Slug, sources.KnownExcept(b.Known, nil), 0)
		if err != nil {
			return nil, false, err
		}
		ids := append([]string(nil), r.Unchanged...)
		for _, p := range r.Jobs {
			ids = append(ids, p.Identifier)
		}
		return ids, r.Partial, nil
	}
	jobs, err := src.FetchJobs(ctx, h, b.Slug)
	if err != nil {
		return nil, false, err
	}
	ids := make([]string, len(jobs))
	for i, p := range jobs {
		ids[i] = p.Identifier
	}
	return ids, false, nil
}

// pageRead: html is the page's start (pageHeadBytes), where its JobPosting is looked for.
type pageRead struct {
	state PageState
	url   string
	html  string
	err   string
}

var loginPath = regexp.MustCompile(`(?i)/(login|log-in|signin|sign-in|sso|auth|account/login)(/|$)`)

// readPage is one GET of a job page or apply link. Only the answer and where
// it landed decide its state: a page's wording isn't read (job ads say "until
// the position is filled"), so a page that stays up after a close reads up,
// and the ATS's list decides whether the job is open. Its error is only a stop.
func readPage(ctx context.Context, rawURL, identifier string, h *fetch.Client, gap time.Duration) (pageRead, error) {
	got, err := h.Page(ctx, rawURL, pageHeadBytes, fetch.Gap(gap), fetch.Header("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8"))
	if err != nil {
		var dns *net.DNSError
		switch status := fail.Status(err); {
		case stops(err):
			return pageRead{}, err
		case fail.Is404(err):
			return pageRead{state: PageGone}, nil
		case errors.As(err, &dns) && dns.IsNotFound:
			// A host DNS says doesn't exist (a custom careers domain let go: Recruitee's careers_url keeps it) is a link nobody can follow.
			return pageRead{state: PageGone, err: errorText(err)}, nil
		case status == 401:
			return pageRead{state: PageLogin, err: err.Error()}, nil
		case status == 403 || status == 429:
			return pageRead{state: PageBlocked, err: err.Error()}, nil
		}
		return pageRead{state: PageError, err: errorText(err)}, nil
	}
	moved := ""
	if urlKey(got.URL) != urlKey(rawURL) {
		moved = got.URL
	}
	if moved != "" {
		if u, err := url.Parse(moved); err == nil && loginPath.MatchString(u.EscapedPath()) {
			return pageRead{state: PageLogin, url: moved}, nil
		}
		if landedHome(rawURL, moved, identifier) {
			return pageRead{state: PageHome, url: moved}, nil
		}
	}
	return pageRead{state: PageUp, url: moved, html: got.Text}, nil
}

var errorMarker = regexp.MustCompile(`(?i)[?&](error|not_?found)\b|/oops\b`)

// Path parts that name a board or a page kind, not a job.
var generic = map[string]bool{"careers": true, "career": true, "positions": true, "position": true, "openings": true, "opening": true, "details": true, "apply": true, "application": true, "vacancies": true, "external": true}

// landedHome: a redirect away from the job: to an error marker ("?error=true",
// "?not_found=true", "/oops"), or to a shorter path that has lost every part
// naming the job (the careers home). A redirect that keeps the job's id or
// its slug (a locale prefix, Recruitee's apply link landing on
// /positions/<slug>) is the job.
func landedHome(from, to, identifier string) bool {
	a, err1 := url.Parse(from)
	b, err2 := url.Parse(to)
	if err1 != nil || err2 != nil {
		return false
	}
	search := ""
	if b.RawQuery != "" {
		search = "?" + b.RawQuery
	}
	if errorMarker.MatchString(b.EscapedPath() + search) {
		return true
	}
	target := strings.ToLower(decoded(b.EscapedPath() + search))
	for _, s := range append([]string{identifier}, strings.Split(a.EscapedPath(), "/")...) {
		s = strings.ToLower(decoded(s))
		if len([]rune(s)) >= 6 && !generic[s] && strings.Contains(target, s) {
			return false
		}
	}
	depth := func(u *url.URL) int {
		n := 0
		for _, p := range strings.Split(u.EscapedPath(), "/") {
			if p != "" {
				n++
			}
		}
		return n
	}
	return depth(b) < depth(a)
}

// decoded is percent-decoded where it is valid ("/jobs/100%-remote" isn't), else as written.
func decoded(s string) string {
	if d, err := url.PathUnescape(s); err == nil {
		return d
	}
	return s
}

// ownPosting is the page's JobPosting for this job: one whose url, identifier
// or @id names it; else the page's only one (it is the job's own URL).
// Several and none naming the job: none.
func ownPosting(html string, j SampledJob) (ld.JobPosting, bool) {
	all := ld.JobPostings(html)
	key := urlKey(j.URL)
	id := strings.ToLower(j.Identifier)
	base, _ := url.Parse(j.URL)
	names := func(p ld.JobPosting) bool {
		cands := []any{p["url"], p["@id"], p["identifier"]}
		if m, ok := p["identifier"].(map[string]any); ok {
			cands = append(cands, m["value"])
		}
		for _, v := range cands {
			var s string
			switch t := v.(type) {
			case string:
				s = t
			case float64:
				s = strconv.FormatFloat(t, 'f', -1, 64)
			}
			if s == "" {
				continue
			}
			l := strings.ToLower(s)
			if l == id || strings.Contains(l, "/"+id) {
				return true
			}
			if base != nil {
				if u, err := base.Parse(s); err == nil && urlKey(u.String()) == key {
					return true
				}
			}
		}
		return false
	}
	for _, p := range all {
		if names(p) {
			return p, true
		}
	}
	if len(all) == 1 {
		return all[0], true
	}
	return nil, false
}

func factsOfRow(j SampledJob) Facts {
	f := Facts{Title: j.Title, Countries: CountriesOf(j.Locations), Workplace: j.WorkplaceType}
	if j.SalaryMin != 0 || j.SalaryMax != 0 {
		f.Pay = &job.Salary{MinValue: j.SalaryMin, MaxValue: j.SalaryMax, Currency: j.SalaryCurrency, UnitText: j.SalaryUnit}
	}
	return f
}

// errorText is an error as the result's detail keeps it: its kind and message, cut at 300 characters.
func errorText(err error) string {
	s := errorName(err) + ": " + err.Error()
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300])
	}
	return s
}

// errorName names an error as the TypeScript audit did (its class name), so old and new rows read alike.
func errorName(err error) string {
	var (
		nf *fail.NotFound
		he *fail.HTTPError
		nh *fail.NotHTTPS
		hb *fail.HostBusy
		to *fail.Timeout
	)
	switch {
	case errors.As(err, &nf):
		return "NotFound"
	case errors.As(err, &he):
		return "HttpError"
	case errors.As(err, &nh):
		return "NotHttps"
	case errors.As(err, &hb):
		return "HostBusy"
	case errors.As(err, &to):
		return "TimeoutError"
	}
	return "Error"
}
