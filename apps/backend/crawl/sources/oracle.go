package sources

// Oracle Recruiting Cloud (Oracle Fusion HCM): each employer's Fusion instance
// ("pod") has its own host, {pod}.fa[.{region}].oraclecloud.com, and one or
// more career sites on it (CX_1, CX_1001…), read through the REST API the
// site's own page uses. A paged list (short text only), then one request per
// posting for its full text; a scheduled check fetches the text only for
// postings we don't have yet (FetchNew).
//
//	GET /hcmRestApi/resources/latest/recruitingCESites?finder=SiteByNumberFinder;SiteNumber={site}
//	GET /hcmRestApi/resources/latest/recruitingCEJobRequisitions?finder=findReqs;siteNumber={site},limit=200,offset=N
//	GET /hcmRestApi/resources/latest/recruitingCEJobRequisitionDetails?finder=ById;Id="{id}",siteNumber={site}
//
// The company id is the host without ".oraclecloud.com", then the site:
// jpmc.fa/CX_1001, eeho.fa.us2/CX_45001, fa-evmr-saasfaprod1.fa.ocs/CX_1.
//
// The list ignores a site number it doesn't know (it answers with the pod's
// default site), so each check first looks the site up: gone or inactive = NotFound.
// The pods answer robots.txt with a WAF block page (403), not a file: nothing disallowed.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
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
	// Each pod is its own host, but pods share Oracle's regional data centres; a
	// list page of 200 takes 2–4 s to answer, so the gap rarely binds.
	oracleGap = 700 * time.Millisecond
	// Sites checked at once, per crawler process: a big new site spends minutes on
	// details, and more would hold crawl slots every other ATS needs.
	oracleMaxInFlight = 2
	// The most the list gives per request.
	oraclePage = 200
	// A sanity cap on one site's list (JPMorgan Chase: ~6,500).
	oracleMaxListed = 20_000
	// One detail request per new posting: a check fetches at most this many and
	// leaves the rest for the next check, so a big new site fills in over several checks.
	oracleMaxDetails = 200
	oracleAPI        = "/hcmRestApi/resources/latest"
)

var (
	oracleSlug     = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,62}\.fa(?:\.[a-z0-9]{1,20})?)/(CX_\d{1,12})$`)
	oracleHost     = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,62}\.fa(?:\.[a-z0-9]{1,20})?)\.oraclecloud\.com$`)
	oracleSitePath = regexp.MustCompile(`(?i)^/hcmUI/CandidateExperience/[a-z]{2}(?:[-_][a-z]{2,4})?/sites/(CX_\d{1,12})(?:[/?#]|$)`)
	oraclePayField = regexp.MustCompile(`(?i)pay|salary|compensation|wage`)
	oracleSiteWord = regexp.MustCompile(`(?i)\b(candidate experience|external|internal|career(s)?|job(s)?|site|page|portal)\b`)
	oracleTail     = regexp.MustCompile(`[\s\-–:|]+$`)
	oracleSpaces   = regexp.MustCompile(`\s+`)
)

var oracleWorkplace = map[string]job.WorkplaceType{"ORA_ON_SITE": job.Onsite, "ORA_HYBRID": job.Hybrid, "ORA_REMOTE": job.Remote}

var oracle = register(&Source{
	ID:          job.Oracle,
	Gap:         oracleGap,
	MaxInFlight: oracleMaxInFlight,
	Validate: func(company string) error {
		if !oracleSlug.MatchString(company) {
			return fmt.Errorf("invalid Oracle career site (pod.fa[.region]/CX_n): %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		r, err := oracleFetchNew(ctx, h, company, IDs{}, 0)
		return r.Jobs, err
	},
	FetchNew: oracleFetchNew,
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, wanted Known) ([]string, bool, error) {
		origin, site := oracleParts(company)
		// A site that's gone is NotFound, not the pod's default site's list.
		if _, err := oracleSiteInfo(ctx, h, origin, site); err != nil {
			return nil, false, err
		}
		_, order, complete, err := oracleList(ctx, h, origin, site, wanted)
		return order, !complete, err
	},
	NameOf: func(company string) string {
		// A pod's name is often the employer's short name (jpmc); Oracle's generated ones (fa-evmr-saasfaprod1) say nothing.
		pod, _, _ := strings.Cut(oracleTenant(company), ".")
		if strings.HasPrefix(pod, "fa-") {
			return company
		}
		return strings.ToUpper(pod)
	},
	// One pod is one employer's Fusion instance, whatever sites it runs (JPMorgan: CX_1001, Chase CX_1002…).
	TenantOf: oracleTenant,
})

// oracleTenant is the pod of a company id: "jpmc.fa/CX_1001" → "jpmc.fa".
func oracleTenant(company string) string {
	t, _, _ := strings.Cut(company, "/")
	return t
}

// OracleCompanyFromURL turns an Oracle career site's address into our company
// id ("pod.fa[.region]/CX_n"), or "" when it isn't one. Takes any page of the site:
// https://jpmc.fa.oraclecloud.com/hcmUI/CandidateExperience/en/sites/CX_1001/job/210698138
// A site reached by its URL name (/sites/jobsearch) isn't taken: only the site
// number names it once, and the same site under two ids would be crawled twice.
func OracleCompanyFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	pod := oracleHost.FindStringSubmatch(strings.ToLower(u.Hostname()))
	site := oracleSitePath.FindStringSubmatch(u.EscapedPath())
	if pod == nil || site == nil {
		return ""
	}
	company := pod[1] + "/" + strings.ToUpper(site[1])
	if !oracleSlug.MatchString(company) {
		return ""
	}
	return company
}

func oracleParts(company string) (origin, site string) {
	m := oracleSlug.FindStringSubmatch(company)
	return "https://" + m[1] + ".oraclecloud.com", m[2]
}

type oracleSite struct {
	SiteNumber            string `json:"SiteNumber"`
	SiteName              string `json:"SiteName"`
	StatusCode            string `json:"StatusCode"`
	SeoOrganizationName   string `json:"SeoOrganizationName"`
	SeoOrganizationSameAs string `json:"SeoOrganizationSameAs"`
}

type oracleListed struct {
	ID         string `json:"Id"`
	Title      string `json:"Title"`
	PostedDate string `json:"PostedDate"`
}

type oracleLocation struct {
	Name        string `json:"Name"`
	CountryCode string `json:"CountryCode"`
}

type oracleDetail struct {
	ID                          string           `json:"Id"`
	Title                       string           `json:"Title"`
	Category                    string           `json:"Category"`
	JobFunction                 string           `json:"JobFunction"`
	JobSchedule                 string           `json:"JobSchedule"`
	ContractType                string           `json:"ContractType"`
	WorkerType                  string           `json:"WorkerType"`
	ExternalPostedStartDate     string           `json:"ExternalPostedStartDate"`
	ExternalPostedEndDate       string           `json:"ExternalPostedEndDate"`
	ExternalDescriptionStr      string           `json:"ExternalDescriptionStr"`
	ExternalResponsibilitiesStr string           `json:"ExternalResponsibilitiesStr"`
	ExternalQualificationsStr   string           `json:"ExternalQualificationsStr"`
	OrganizationDescriptionStr  string           `json:"OrganizationDescriptionStr"`
	CorporateDescriptionStr     string           `json:"CorporateDescriptionStr"`
	PrimaryLocation             string           `json:"PrimaryLocation"`
	PrimaryLocationCountry      string           `json:"PrimaryLocationCountry"`
	WorkplaceTypeCode           string           `json:"WorkplaceTypeCode"`
	SecondaryLocations          []oracleLocation `json:"secondaryLocations"`
	RequisitionFlexFields       []struct {
		Prompt string `json:"Prompt"`
		Value  string `json:"Value"`
	} `json:"requisitionFlexFields"`
}

func oracleFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	origin, site := oracleParts(company)
	about, err := oracleSiteInfo(ctx, h, origin, site)
	if err != nil {
		return NewJobs{}, err
	}
	_, order, complete, err := oracleList(ctx, h, origin, site, nil)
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
	take, more := DetailTurn(fresh, oracleMaxDetails, maxDetails)
	for _, id := range take {
		u := origin + oracleAPI + "/recruitingCEJobRequisitionDetails?onlyData=true&expand=all&finder=ById;Id=" +
			url.PathEscape(`"`+id+`"`) + ",siteNumber=" + site
		var answer struct {
			Items []oracleDetail `json:"items"`
		}
		if err := h.JSON(ctx, u, &answer, fetch.Gap(oracleGap)); err != nil {
			if fail.Is404(err) {
				continue // closed between the list and now: skip it
			}
			return NewJobs{}, err
		}
		if len(answer.Items) == 0 {
			continue // no item: closed between the list and now
		}
		page := origin + "/hcmUI/CandidateExperience/en/sites/" + site + "/job/" + url.PathEscape(id)
		if j, ok := mapOracle(company, page, answer.Items[0], about); ok {
			out.Jobs = append(out.Jobs, j)
		}
	}
	// Postings past the detail budget are new (never stored), so a complete
	// list still says which stored jobs closed; More has the crawler come back for them soon.
	out.Partial, out.More = !complete, more
	return out, nil
}

// oracleSiteInfo looks the site up, so a check of a site that's gone (or was
// never there) fails as moved instead of reading the pod's default site.
func oracleSiteInfo(ctx context.Context, h *fetch.Client, origin, site string) (oracleSite, error) {
	u := origin + oracleAPI + "/recruitingCESites?onlyData=true&fields=SiteNumber,SiteName,StatusCode,SeoOrganizationName,SeoOrganizationSameAs&finder=SiteByNumberFinder;SiteNumber=" + site
	var answer struct {
		Items json.RawMessage `json:"items"`
	}
	if err := h.JSON(ctx, u, &answer, fetch.Gap(oracleGap)); err != nil {
		return oracleSite{}, err
	}
	items, err := text.List[oracleSite](answer.Items, "Oracle sites")
	if err != nil {
		return oracleSite{}, err
	}
	// The pod answered with its list of sites, and this one isn't an active one: gone.
	for _, s := range items {
		if s.SiteNumber == site {
			if s.StatusCode != "ORA_ACTIVE" {
				break
			}
			return s, nil
		}
	}
	return oracleSite{}, &fail.NotFound{URL: u}
}

// oracleList is every posting on the site by id, in list order, and whether
// the list was read whole. With wanted, it stops once every one of those was
// seen (then not complete).
func oracleList(ctx context.Context, h *fetch.Client, origin, site string, wanted Known) (map[string]oracleListed, []string, bool, error) {
	listed := map[string]oracleListed{}
	var order []string
	// Known only answers Has: the ids to wait for can be told only from a set we can walk.
	var missing map[string]bool
	if ids, ok := wanted.(IDs); ok {
		missing = make(map[string]bool, len(ids))
		for id, held := range ids {
			if held {
				missing[id] = true
			}
		}
	}
	total := -1.0 // unknown until the first page
	rows := 0
	for rows < oracleMaxListed {
		// Newest first, so postings opened during the read push the list down (seen twice, none missed).
		u := origin + oracleAPI + "/recruitingCEJobRequisitions?onlyData=true&expand=requisitionList&finder=findReqs;siteNumber=" + site +
			",facetsList=NONE,limit=" + strconv.Itoa(oraclePage) + ",offset=" + strconv.Itoa(rows) + ",sortBy=POSTING_DATES_DESC"
		var answer struct {
			Items []struct {
				TotalJobsCount  *float64        `json:"TotalJobsCount"`
				RequisitionList json.RawMessage `json:"requisitionList"`
			} `json:"items"`
		}
		if err := h.JSON(ctx, u, &answer, fetch.Gap(oracleGap)); err != nil {
			return nil, nil, false, err
		}
		// A changed shape (or an error answered as 200) must fail the check, not read as "no postings".
		if len(answer.Items) == 0 {
			return nil, nil, false, fail.Shapef("Oracle list without its postings: %s %s", origin, site)
		}
		page := answer.Items[0]
		postings, err := text.List[oracleListed](page.RequisitionList, fmt.Sprintf("Oracle list of %s %s", origin, site))
		if err != nil {
			return nil, nil, false, err
		}
		// Only the first page's total counts: a posting closed during the read pulls the rest up, and one is skipped.
		// No total: complete can't be told, so the list is partial.
		if total < 0 {
			total = math.Inf(1)
			if page.TotalJobsCount != nil {
				total = *page.TotalJobsCount
			}
		}
		rows += len(postings)
		for _, p := range postings {
			id := strings.TrimSpace(p.ID)
			if id == "" {
				continue
			}
			// Ids like "210260948_300015306781955_ORA_DELETED" are deleted postings the list still counts.
			if _, seen := listed[id]; !seen && !strings.HasSuffix(id, "_ORA_DELETED") {
				listed[id] = p
				order = append(order, id)
			}
			delete(missing, id)
		}
		// Read to the end (a short page), not to the count: a posting opened during the read pushes the last one further down.
		// Complete = at least every row the first page promised (a closure mid-read leaves the count short: partial).
		if len(postings) < oraclePage {
			return listed, order, float64(rows) >= total, nil
		}
		if missing != nil && len(missing) == 0 {
			break
		}
	}
	return listed, order, false, nil
}

func mapOracle(company, pageURL string, d oracleDetail, site oracleSite) (job.Posting, bool) {
	title, id := strings.TrimSpace(d.Title), strings.TrimSpace(d.ID)
	if title == "" || id == "" {
		return job.Posting{}, false
	}
	var places []job.Place
	if p := oraclePlace(d.PrimaryLocation, d.PrimaryLocationCountry); p != (job.Place{}) {
		places = append(places, p)
	}
	for _, l := range d.SecondaryLocations {
		if p := oraclePlace(l.Name, l.CountryCode); p != (job.Place{}) {
			places = append(places, p)
		}
	}
	// Fields the employer added to its postings (pay, travel…), as written.
	var extras []string
	pay := ""
	for _, f := range d.RequisitionFlexFields {
		prompt, value := strings.TrimSpace(f.Prompt), strings.TrimSpace(f.Value)
		if prompt == "" || value == "" {
			continue
		}
		extras = append(extras, prompt+": "+value)
		if pay == "" && oraclePayField.MatchString(prompt) {
			pay = value
		}
	}
	var about []string
	for _, s := range []string{d.OrganizationDescriptionStr, d.CorporateDescriptionStr} {
		if s != "" {
			about = append(about, s)
		}
	}
	var parts []string
	for _, s := range []string{
		text.HTMLToText(d.ExternalDescriptionStr),
		oracleSection("Responsibilities", d.ExternalResponsibilitiesStr),
		oracleSection("Qualifications", d.ExternalQualificationsStr),
		strings.Join(extras, "\n"),
		oracleSection("About us", strings.Join(about, "\n")),
	} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	var labels []string
	for _, s := range []string{d.JobSchedule, d.ContractType, d.WorkerType} {
		if s != "" {
			labels = append(labels, s)
		}
	}
	out := job.Posting{
		Source:       job.Oracle,
		Company:      company,
		Identifier:   id,
		Title:        title,
		Description:  strings.Join(parts, "\n\n"),
		URL:          pageURL,
		DatePosted:   strings.TrimSpace(d.ExternalPostedStartDate),
		ValidThrough: strings.TrimSpace(d.ExternalPostedEndDate),
		HiringOrganization: job.Organization{
			Name:   oracleEmployerName(site),
			SameAs: strings.TrimSpace(site.SeoOrganizationSameAs),
		},
		EmploymentType:       rules.EmploymentTypeFromLabel(strings.Join(labels, " ")),
		JobLocation:          places,
		OccupationalCategory: workdayStr(d.JobFunction, d.Category),
		WorkplaceType:        oracleWorkplace[d.WorkplaceTypeCode],
	}
	if pay != "" {
		countries := make([]string, len(places))
		for i, p := range places {
			countries[i] = p.AddressCountry
		}
		out.BaseSalary = rules.SalaryFrom(pay, countries)
	}
	return out, true
}

func oracleSection(heading, html string) string {
	t := text.HTMLToText(html)
	if t == "" {
		return ""
	}
	return "## " + heading + "\n\n" + t
}

// oraclePlace reads "Brea, CA, United States" as city and region, the country
// from its code; "Tokyo-To, Japan" as city only; a lone name as the country.
func oraclePlace(name, country string) job.Place {
	var pieces []string
	for _, s := range strings.Split(name, ",") {
		if s = strings.TrimSpace(s); s != "" {
			pieces = append(pieces, s)
		}
	}
	var p job.Place
	if len(pieces) >= 2 {
		p.AddressLocality = pieces[0]
	}
	if len(pieces) >= 3 {
		p.AddressRegion = pieces[1]
	}
	if c := strings.TrimSpace(country); c != "" {
		p.AddressCountry = strings.ToUpper(c)
	} else if len(pieces) == 1 {
		p.AddressCountry = pieces[0]
	}
	return p
}

// oracleEmployerName is the site's own name for the employer, else its title
// without the boilerplate ("JPMC Candidate Experience page" → "JPMC").
func oracleEmployerName(site oracleSite) string {
	if n := strings.TrimSpace(site.SeoOrganizationName); n != "" {
		return n
	}
	n := oracleSiteWord.ReplaceAllString(site.SiteName, " ")
	n = oracleTail.ReplaceAllString(n, "")
	return strings.TrimSpace(oracleSpaces.ReplaceAllString(n, " "))
}
