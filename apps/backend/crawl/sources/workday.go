package sources

// Workday: each employer ("tenant") has career sites on {tenant}.{wdN}.myworkdayjobs.com,
// read through the same JSON the site's own page uses. A paged list, then one
// request per posting for its text; a scheduled check fetches the text only for
// postings we don't have yet (FetchNew).
//
//	POST https://{tenant}.{wdN}.myworkdayjobs.com/wday/cxs/{tenant}/{site}/jobs
//	     {"appliedFacets":{},"limit":20,"offset":N,"searchText":""}
//	GET  https://{tenant}.{wdN}.myworkdayjobs.com/wday/cxs/{tenant}/{site}{externalPath}
//
// The company id is "{tenant}/{wdN}/{site}", e.g. nvidia/wd5/NVIDIAExternalCareerSite.
//
// The list stops at 2,000 postings: past offset 2,000 it starts again from the
// first page, and `total` never says more than 2,000. A bigger site is read once
// per value of one of its filters (job family, time type…), each under the cap.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	// Each tenant has its own host, but they share Workday's data centres (wd1,
	// wd3, wd5, wd12, wd103…, the label in the host), each its own servers that
	// answer 429 to bursts: the gap is kept per data centre (fetch.PaceKey).
	workdayGap = 700 * time.Millisecond
	// Sites checked at once, per crawler process. They spread over the data
	// centres (most are on wd1, wd3 and wd5), so a few run on each; more only
	// queue on a centre's gap.
	workdayMaxInFlight = 8
	// Workday refuses any other page size (400).
	workdayPage = 20
	// Where Workday's list stops (see above).
	workdayListCap = 2000
	// A sanity cap on one site's postings over all its filter values.
	workdayMaxListed = 20_000
	// One detail request per new posting: a check fetches at most this many
	// (~2.5 minutes) and leaves the rest for the next check, so a new site
	// (NVIDIA: ~2,700 postings) fills in over several checks instead of holding
	// a slot for half an hour.
	workdayMaxDetails = 200
)

// Workday's standard filters that give each posting exactly one value, best split first (most values, smallest each).
var workdayOnePerPosting = []string{"jobFamilyGroup", "workerSubType", "timeType"}

var (
	workdaySlug    = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,62})/(wd\d{1,3})/([A-Za-z0-9][A-Za-z0-9_-]{0,99})$`)
	workdayHost    = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,62})\.(wd\d{1,3})\.myworkdayjobs\.com$`)
	workdayLocale  = regexp.MustCompile(`(?i)^[a-z]{2}(-[a-z]{2,4})?$`)
	workdayOwnPath = regexp.MustCompile(`(?i)^(wday|cxs|static|assets)$`)
	workdayJobPath = regexp.MustCompile(`^/job/[^?#]+$`)
	workdayPosted  = regexp.MustCompile(`^posted (\d+) days? ago$`)
	workdayHybrid  = regexp.MustCompile(`hybrid|\bflex`)
	workdayRemote  = regexp.MustCompile(`remote|virtual|work from home`)
	workdayOnsite  = regexp.MustCompile(`on-?site|office`)
)

var workday = register(&Source{
	ID:          job.Workday,
	Gap:         workdayGap,
	MaxInFlight: workdayMaxInFlight,
	// Each company a subdomain of a data centre's backend: paced per data centre (fetch.PaceKey).
	PaceByDomain: true,
	Validate: func(company string) error {
		if !workdaySlug.MatchString(company) {
			return fmt.Errorf("invalid Workday site (tenant/wdN/site): %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		r, err := workdayFetchNew(ctx, h, company, IDs{}, 0)
		return r.Jobs, err
	},
	FetchNew: workdayFetchNew,
	NameOf: func(company string) string {
		t := workdayTenant(company)
		if t == "" {
			return ""
		}
		return strings.ToUpper(t[:1]) + t[1:]
	},
	// A tenant runs several sites (External, External_FR, Careers_DE…), on any wdN: one employer.
	TenantOf: workdayTenant,
})

// workdayTenant is the tenant (the employer's account) of a company id: "nvidia/wd5/NVIDIAExternalCareerSite" → "nvidia".
func workdayTenant(company string) string {
	t, _, _ := strings.Cut(company, "/")
	return t
}

// WorkdayCompanyFromURL turns a myworkdayjobs.com address into our company id
// ("tenant/wdN/site"), or "" when it isn't a career site's page. Takes any page
// of the site: https://nvidia.wd5.myworkdayjobs.com/en-US/NVIDIAExternalCareerSite/job/…
// A two-letter site name would be read as a locale and dropped (none seen).
func WorkdayCompanyFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	host := workdayHost.FindStringSubmatch(strings.ToLower(u.Hostname()))
	if host == nil {
		return ""
	}
	var segments []string
	for _, s := range strings.Split(u.EscapedPath(), "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}
	// An optional locale first: /en-US/, /fr-FR/, /de/.
	if len(segments) > 0 && workdayLocale.MatchString(segments[0]) {
		segments = segments[1:]
	}
	// Workday's own paths (the JSON API, assets) and files are not sites.
	if len(segments) == 0 || workdayOwnPath.MatchString(segments[0]) {
		return ""
	}
	company := host[1] + "/" + host[2] + "/" + segments[0]
	if !workdaySlug.MatchString(company) {
		return ""
	}
	return company
}

type workdayParts struct{ origin, site, api string }

func workdayPartsOf(company string) workdayParts {
	m := workdaySlug.FindStringSubmatch(company)
	origin := "https://" + m[1] + "." + m[2] + ".myworkdayjobs.com"
	return workdayParts{origin: origin, site: m[3], api: origin + "/wday/cxs/" + m[1] + "/" + m[3]}
}

// WorkdayRecord reads one posting's record (…/wday/cxs/<tenant>/<site>/job/…)
// into v. A posting taken off the site answers 404 on some tenants (Workday's
// own) and 403 with errorCode S22 "permission denied" on others (NVIDIA: every
// one of the postings its list had dropped, 2026-12-09; a path that never was
// a posting is 404 S21): both are fail.NotFound. Any other 403 (a firewall's
// page) stays an HTTP error, never read as gone. The truth audit reads
// postings through this too.
func WorkdayRecord(ctx context.Context, h *fetch.Client, url string, v any) error {
	err := h.JSON(ctx, url, v, fetch.Gap(workdayGap))
	var he *fail.HTTPError
	if errors.As(err, &he) && he.Status == 403 && workdayError(he.Body) == "S22" {
		return &fail.NotFound{URL: url}
	}
	return err
}

// workdayError is the errorCode of Workday's JSON error answer ({"errorCode":"S22","httpStatus":403,…}), if it is one.
func workdayError(body string) string {
	var e struct {
		ErrorCode any `json:"errorCode"`
	}
	if json.Unmarshal([]byte(body), &e) != nil {
		return ""
	}
	s, _ := e.ErrorCode.(string)
	return s
}

type workdayListed struct {
	Title        string `json:"title"`
	ExternalPath string `json:"externalPath"`
	PostedOn     string `json:"postedOn"`
}

type workdayFacetValue struct {
	ID             string  `json:"id"`
	Descriptor     string  `json:"descriptor"`
	Count          float64 `json:"count"`
	FacetParameter string  `json:"facetParameter"`
	// nil: a leaf (no nested values); an empty list is still a group.
	Values []workdayFacetValue `json:"values"`
}

type workdayFacet struct {
	FacetParameter string              `json:"facetParameter"`
	Values         []workdayFacetValue `json:"values"`
}

type workdayPageAnswer struct {
	Total       float64         `json:"total"`
	JobPostings json.RawMessage `json:"jobPostings"`
	Facets      []workdayFacet  `json:"facets"`
}

type workdayDetail struct {
	JobPostingInfo *struct {
		ID                     string   `json:"id"`
		Title                  string   `json:"title"`
		JobDescription         string   `json:"jobDescription"`
		Location               string   `json:"location"`
		AdditionalLocations    []string `json:"additionalLocations"`
		PostedOn               *string  `json:"postedOn"`
		StartDate              string   `json:"startDate"`
		EndDate                string   `json:"endDate"`
		TimeType               string   `json:"timeType"`
		RemoteType             string   `json:"remoteType"`
		JobReqID               string   `json:"jobReqId"`
		ExternalURL            string   `json:"externalUrl"`
		JobRequisitionLocation struct {
			Country struct {
				Alpha2Code string `json:"alpha2Code"`
			} `json:"country"`
		} `json:"jobRequisitionLocation"`
	} `json:"jobPostingInfo"`
}

func workdayFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	p := workdayPartsOf(company)
	// A site we hold jobs from was read before: a 422 there is a passing refusal, not a site that isn't there.
	listed, order, complete, err := workdayList(ctx, h, p.api, workdayHoldsNone(known))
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
	take, more := DetailTurn(fresh, workdayMaxDetails, maxDetails)
	for _, id := range take {
		l := listed[id]
		var d workdayDetail
		if err := WorkdayRecord(ctx, h, p.api+l.ExternalPath, &d); err != nil {
			if fail.Is404(err) {
				continue // closed between the list and now: skip it
			}
			return NewJobs{}, err
		}
		if j, ok := mapWorkday(company, id, p.origin+"/"+p.site+l.ExternalPath, d, l, time.Now()); ok {
			out.Jobs = append(out.Jobs, j)
		}
	}
	// Postings past the detail budget are new (never stored), so a complete
	// list still says which stored jobs closed; More has the crawler come back for them soon.
	out.Partial, out.More = !complete, more
	return out, nil
}

// workdayHoldsNone says the crawler holds no job of this board (a site never read).
// Known only answers Has, so this works for IDs and anything that can count.
func workdayHoldsNone(known Known) bool {
	switch k := known.(type) {
	case nil:
		return true
	case IDs:
		return len(k) == 0
	case interface{ Len() int }:
		return k.Len() == 0
	}
	return false
}

type workdayFlatFacet struct {
	parameter string
	values    []workdayFacetValue
}

func (f workdayFlatFacet) total() float64 {
	n := 0.0
	for _, v := range f.values {
		n += v.Count
	}
	return n
}

func (f workdayFlatFacet) underCap() bool {
	for _, v := range f.values {
		if v.Count >= workdayListCap {
			return false
		}
	}
	return true
}

// workdayList is every posting on the site by id (the last piece of its
// path), with the ids in list order, and whether the list was read whole.
func workdayList(ctx context.Context, h *fetch.Client, api string, unknownSite bool) (map[string]workdayListed, []string, bool, error) {
	l := &workdayListing{byID: map[string]workdayListed{}}
	// The first page's total says whether the site fits under the cap; if not, splitting is the only way to see it all.
	reachedEnd, facets, err := l.readAll(ctx, h, api, map[string][]string{}, true, unknownSite)
	if err != nil || reachedEnd {
		return l.byID, l.order, err == nil, err
	}

	// Over the cap: read the site once per value of one filter, each value under the cap.
	// Workday's own job family, worker type and time type hold one value per
	// posting, so their counts add up to the site's real size (checked on NVIDIA,
	// Salesforce, Cisco, Intel, Adobe: the sum equals `total` exactly). Place
	// filters (and tenants' own, like Salesforce's country one) give a posting
	// several values, so their sums run past it: never used to judge completeness.
	flat := workdayFlatFacets(facets)
	var exclusive []workdayFlatFacet
	for _, p := range workdayOnePerPosting {
		for _, f := range flat {
			if f.parameter == p {
				exclusive = append(exclusive, f)
			}
		}
	}
	split, splitExclusive := -1, false
	for i, f := range exclusive {
		if f.underCap() {
			split, splitExclusive = i, true
			break
		}
	}
	var chosen workdayFlatFacet
	if splitExclusive {
		chosen = exclusive[split]
	} else {
		// No exclusive filter fits under the cap: split on the biggest other one to see more, but stay partial.
		found := false
		for _, f := range flat {
			if f.underCap() && (!found || f.total() > chosen.total()) {
				chosen, found = f, true
			}
		}
		if !found {
			return l.byID, l.order, false, nil
		}
	}

	whole := true
	for _, v := range chosen.values {
		if len(l.byID) >= workdayMaxListed {
			return l.byID, l.order, false, nil
		}
		end, _, err := l.readAll(ctx, h, api, map[string][]string{chosen.parameter: {v.ID}}, false, false)
		if err != nil {
			return nil, nil, false, err
		}
		whole = whole && end
	}
	// Each value read to its end (a short last page) saw all of that value. What
	// can still hide is a posting with no value in the split filter: an exclusive
	// filter's sum is the number of postings that have one, so when the split's
	// sum is as big as every other exclusive filter's, none is missing. Both
	// come from the same first page, so postings opening or closing during the
	// read (minutes on a big site) can't make it look partial.
	complete := whole && splitExclusive
	if complete {
		for _, f := range exclusive {
			if f.total() > chosen.total() {
				complete = false
			}
		}
	}
	return l.byID, l.order, complete, nil
}

type workdayListing struct {
	byID  map[string]workdayListed
	order []string
}

// readAll pages through one filtered view; reachedEnd: it ended before the cap.
// facets are the first page's (Workday's filters with their counts).
func (l *workdayListing) readAll(ctx context.Context, h *fetch.Client, api string, applied map[string][]string, stopIfCapped, unknownSite bool) (reachedEnd bool, facets []workdayFacet, err error) {
	for offset := 0; offset < workdayListCap; offset += workdayPage {
		var page workdayPageAnswer
		body := map[string]any{"appliedFacets": applied, "limit": workdayPage, "offset": offset, "searchText": ""}
		err := h.JSON(ctx, api+"/jobs", &page, fetch.Gap(workdayGap), fetch.PostJSON(body))
		if err != nil {
			// A tenant that isn't on this data centre (or doesn't exist) answers 422, not 404. Only for a
			// site we never read: one we hold jobs from stays an error, so a 422 burst can't move it.
			var he *fail.HTTPError
			if unknownSite && offset == 0 && errors.As(err, &he) && he.Status == 422 {
				return false, nil, &fail.NotFound{URL: he.URL}
			}
			return false, nil, err
		}
		if facets == nil {
			facets = page.Facets
		}
		// Only the first page carries the real total.
		if offset == 0 && stopIfCapped && page.Total >= workdayListCap {
			return false, facets, nil
		}
		// No list is a changed answer, not the end of the list: that would close every posting past it.
		postings, err := text.List[workdayListed](page.JobPostings, "Workday jobPostings")
		if err != nil {
			return false, nil, err
		}
		for _, p := range postings {
			if id := workdayIDOf(p.ExternalPath); id != "" {
				if _, seen := l.byID[id]; !seen {
					l.byID[id] = p
					l.order = append(l.order, id)
				}
			}
		}
		if len(postings) < workdayPage {
			return true, facets, nil
		}
	}
	return false, facets, nil
}

// workdayFlatFacets are the filters, with nested groups (locationMainGroup → locations, locationHierarchy1…) flattened.
func workdayFlatFacets(facets []workdayFacet) []workdayFlatFacet {
	var out []workdayFlatFacet
	var walk func(parameter string, values []workdayFacetValue)
	walk = func(parameter string, values []workdayFacetValue) {
		var leaves []workdayFacetValue
		for _, v := range values {
			if v.ID != "" && v.Values == nil {
				leaves = append(leaves, v)
			}
		}
		if parameter != "" && len(leaves) > 0 {
			out = append(out, workdayFlatFacet{parameter: parameter, values: leaves})
		}
		for _, v := range values {
			if v.Values != nil {
				walk(v.FacetParameter, v.Values)
			}
		}
	}
	for _, f := range facets {
		walk(f.FacetParameter, f.Values)
	}
	return out
}

// workdayIDOf is the posting's id: its path's last piece ("Senior-Designer_JR2030722"), the one id both the list and the posting give.
func workdayIDOf(externalPath string) string {
	if !workdayJobPath.MatchString(externalPath) || strings.Contains(externalPath, "..") {
		return ""
	}
	return strings.TrimSpace(externalPath[strings.LastIndexByte(externalPath, '/')+1:])
}

func mapWorkday(company, id, fallbackURL string, d workdayDetail, listed workdayListed, now time.Time) (job.Posting, bool) {
	i := d.JobPostingInfo
	if i == nil {
		return job.Posting{}, false
	}
	title := workdayStr(i.Title, listed.Title)
	if title == "" {
		return job.Posting{}, false
	}
	// Workday's places are free labels ("US, CA, Santa Clara", "India - Bangalore"): kept as written.
	var places []job.Place
	if p := (job.Place{AddressLocality: strings.TrimSpace(i.Location), AddressCountry: strings.TrimSpace(i.JobRequisitionLocation.Country.Alpha2Code)}); p != (job.Place{}) {
		places = append(places, p)
	}
	for _, l := range i.AdditionalLocations {
		if l = strings.TrimSpace(l); l != "" {
			places = append(places, job.Place{AddressLocality: l})
		}
	}
	posted := listed.PostedOn
	if i.PostedOn != nil {
		posted = *i.PostedOn
	}
	date := strings.TrimSpace(i.StartDate)
	if date == "" {
		date = workdayPostedOnDate(posted, now)
	}
	return job.Posting{
		Source:      job.Workday,
		Company:     company,
		Identifier:  id,
		Title:       title,
		Description: text.HTMLToText(i.JobDescription),
		URL:         workdayStr(i.ExternalURL, fallbackURL),
		DatePosted:  date,
		// Workday's hiringOrganization is the legal entity ("2100 NVIDIA USA"), not the employer's name: left out.
		ValidThrough:   strings.TrimSpace(i.EndDate),
		EmploymentType: rules.EmploymentTypeFromLabel(i.TimeType),
		JobLocation:    places,
		WorkplaceType:  workdayWorkplace(i.RemoteType),
	}, true
}

// workdayPostedOnDate reads "Posted Today" / "Posted Yesterday" / "Posted 3
// Days Ago" as an ISO date; "Posted 30+ Days Ago" says no date.
func workdayPostedOnDate(label string, now time.Time) string {
	s := strings.ToLower(strings.TrimSpace(label))
	days := -1
	switch {
	case s == "posted today":
		days = 0
	case s == "posted yesterday":
		days = 1
	default:
		if m := workdayPosted.FindStringSubmatch(s); m != nil {
			days, _ = strconv.Atoi(m[1])
		}
	}
	if days < 0 {
		return ""
	}
	return now.UTC().Add(-time.Duration(days) * 24 * time.Hour).Format(time.DateOnly)
}

// workdayWorkplace reads remoteType, the tenant's own label: "Remote", "Hybrid", "Office - Flexible", "On-site"…
func workdayWorkplace(label string) job.WorkplaceType {
	l := strings.ToLower(label)
	switch {
	case l == "":
		return ""
	case workdayHybrid.MatchString(l): // "Flex", "Flexible", "Office - Flexible"
		return job.Hybrid
	case workdayRemote.MatchString(l):
		return job.Remote
	case workdayOnsite.MatchString(l):
		return job.Onsite
	}
	return ""
}

// workdayStr is the first value that isn't blank, trimmed (TS `str(a) ?? str(b)`).
func workdayStr(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
