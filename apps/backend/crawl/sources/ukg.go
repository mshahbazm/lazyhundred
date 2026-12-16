package sources

// UKG Pro Recruiting (UltiPro): each customer (a tenant code, IBP1000IBP)
// runs one or more job boards (a GUID each) on one of UKG's hosts.
//
//	POST https://{host}/{tenant}/JobBoard/{board}/JobBoardView/LoadSearchResults   the list, 50 a page (totalCount)
//	GET  https://{host}/{tenant}/JobBoard/{board}/OpportunityDetail?opportunityId={id}
//	     one job: its record (text, places, workplace, pay, hours) in the page's script
//
// The list is the endpoint the board's own page calls (robots.txt asks
// crawlers off JobBoardView, the board pages themselves are allowed); it is a
// public, unauthenticated read like every ATS list we use. A check reads the
// page only of jobs we don't have yet (FetchNew).
//
// The company id is "{tenant}/{board}", lowercased (UKG reads both
// caselessly), with "recruiting2:" in front for a tenant on
// recruiting2.ultipro.com: a tenant lives on one host and 404s on the other.
// Job ids are GUIDs, unique across UKG.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/text"
)

const (
	// All boards of a host share it.
	ukgGap      = time.Second
	ukgPageSize = 50
	// 200 pages = 10,000 jobs: a longer list is read up to here and counts as partial.
	ukgMaxPages = 200
	// Pages read per check for new jobs (~3.5 minutes); the rest wait for the next turn.
	ukgMaxDetails = 200
	// Pages in a row without a record, before any had one, that end a check:
	// the page changed shape (a job closed since the list was read has a page
	// without one too, so a few are skipped).
	ukgMaxEmptyFirst = 3
	ukgDefaultHost   = "recruiting"
)

var (
	ukgID        = regexp.MustCompile(`^(?:(recruiting\d+):)?([a-z0-9]{3,20})/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	ukgRecord    = regexp.MustCompile(`(?m)new US\.Opportunity\.CandidateOpportunityDetail\((\{.*\})\);\s*$`)
	ukgBoardName = regexp.MustCompile(`\bjobBoard:\s*\{"Id":"[^"]*","BrandId":"[^"]*","Name":"([^"]{1,120})"`)
	ukgLogoHref  = regexp.MustCompile(`\blogoHref:\s*'([^']*)'`)
	ukgNotLetter = regexp.MustCompile(`[^a-z]`)
	ukgSpaces    = regexp.MustCompile(`\s+`)
	ukgEdges     = regexp.MustCompile(`^[-–|:,\s]+|[-–|:,\s]+$`)
)

// UKG's own enum (its board script: Common.JobLocationType_0 Hybrid, _1 On-site, _2 Remote).
var ukgWorkplace = map[float64]job.WorkplaceType{0: job.Hybrid, 1: job.Onsite, 2: job.Remote}

var ukg = register(&Source{
	ID:           job.UKG,
	GlobalJobIDs: true,
	Gap:          ukgGap,
	// Every board is on one of two hosts: past a couple at once, checks only queue on their gap.
	MaxInFlight: 2,
	Validate: func(company string) error {
		if !ukgID.MatchString(company) {
			return fmt.Errorf("invalid UKG board ([recruiting2:]tenant/board-guid): %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		got, err := ukgFetchNew(ctx, h, company, IDs{}, 0)
		return got.Jobs, err
	},
	FetchNew: ukgFetchNew,
	// One tenant's boards (internal, external, a brand each) are one employer.
	TenantOf: func(company string) string { return strings.SplitN(company, "/", 2)[0] },
	// From the board page: its header logo links to the company's site, when
	// the customer set one (logoHref: '…'). Nothing in UKG's data names the
	// company: its board's title often does ("Ulteig Opportunities", "Join the
	// IBP Team"), without the words every board title has ("Current Openings"
	// names none).
	Profile: &Profile{
		Gives: []ProfileField{GivesName, GivesWebsite},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			board, err := ukgBoardURL(company)
			if err != nil {
				return AtsProfile{}, err
			}
			page, err := h.Text(ctx, board+"/", fetch.Gap(ukgGap), fetch.Header("Accept", "text/html"))
			if err != nil {
				return AtsProfile{}, err
			}
			var p AtsProfile
			if m := ukgLogoHref.FindStringSubmatch(page); m != nil {
				p.Website = strings.TrimSpace(m[1])
			}
			if m := ukgBoardName.FindStringSubmatch(page); m != nil {
				p.Name = ukgCompanyInTitle(m[1])
			}
			return p, nil
		},
	},
})

var ukgTitleWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields("join the our a an at with for team teams career careers opportunity opportunities current open openings jobs job board search my all external internal employment positions position apply now here us view available and of to in welcome page site portal hiring") {
		ukgTitleWords[w] = true
	}
}

// ukgCompanyInTitle is the company a board's title names: "Ulteig
// Opportunities" → "Ulteig", "Join the IBP Team" → "IBP"; "" when only such
// words are left, or more than four others.
func ukgCompanyInTitle(title string) string {
	var words []string
	for _, w := range ukgSpaces.Split(title, -1) {
		if w != "" && !ukgTitleWords[ukgNotLetter.ReplaceAllString(strings.ToLower(w), "")] {
			words = append(words, w)
		}
	}
	if len(words) < 1 || len(words) > 4 {
		return ""
	}
	return strings.TrimSpace(ukgEdges.ReplaceAllString(strings.Join(words, " "), ""))
}

// ukgBoardURL is the board's address: https://{host}/{tenant}/JobBoard/{board}.
func ukgBoardURL(company string) (string, error) {
	m := ukgID.FindStringSubmatch(company)
	if m == nil {
		return "", fmt.Errorf("invalid UKG board: %s", company)
	}
	host := m[1]
	if host == "" {
		host = ukgDefaultHost
	}
	return fmt.Sprintf("https://%s.ultipro.com/%s/JobBoard/%s", host, m[2], m[3]), nil
}

type ukgAddress struct {
	City  string `json:"City"`
	State *struct {
		Code string `json:"Code"`
		Name string `json:"Name"`
	} `json:"State"`
	Country *struct {
		Code string `json:"Code"`
		Name string `json:"Name"`
	} `json:"Country"`
}

type ukgLocation struct {
	Address *ukgAddress `json:"Address"`
}

// ukgOpportunity is one job as the list gives it.
type ukgOpportunity struct {
	ID              string        `json:"Id"`
	Title           string        `json:"Title"`
	JobCategoryName string        `json:"JobCategoryName"`
	PostedDate      string        `json:"PostedDate"`
	Locations       []ukgLocation `json:"Locations"`
}

// ukgDetail is one job's record on its page.
type ukgDetail struct {
	ukgOpportunity
	Description               string   `json:"Description"`
	FullTime                  *bool    `json:"FullTime"`
	HoursPerWeek              any      `json:"HoursPerWeek"`
	JobLocationType           *float64 `json:"JobLocationType"`
	OpportunityIsClosed       bool     `json:"OpportunityIsClosed"`
	CompensationAnnualMinimum any      `json:"CompensationAnnualMinimum"`
	CompensationAnnualMaximum any      `json:"CompensationAnnualMaximum"`
	CompensationHourlyMinimum any      `json:"CompensationHourlyMinimum"`
	CompensationHourlyMaximum any      `json:"CompensationHourlyMaximum"`
	CompensationCurrencyCode  string   `json:"CompensationCurrencyCode"`
	PayRangeVisible           bool     `json:"PayRangeVisible"`
	PayRange                  *struct {
		PayRangeMinimum any `json:"PayRangeMinimum"`
		PayRangeMaximum any `json:"PayRangeMaximum"`
	} `json:"PayRange"`
	PayRangeCurrencyCode string `json:"PayRangeCurrencyCode"`
}

// ukgFetchNew reads the list and the pages of jobs we don't hold. (The TS
// reader ignored maxDetails; a board's first check is meant to read at most
// that many, so it is honoured here.)
func ukgFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	board, err := ukgBoardURL(company)
	if err != nil {
		return NewJobs{}, err
	}
	ids, listed, complete, err := ukgList(ctx, h, board)
	if err != nil {
		return NewJobs{}, err
	}
	var unchanged, fresh []string
	for _, id := range ids {
		if known.Has(id) {
			unchanged = append(unchanged, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	take, more := DetailTurn(fresh, ukgMaxDetails, maxDetails)
	var jobs []job.Posting
	records, empty := 0, 0
	for _, id := range take {
		p, read, err := ukgReadDetail(ctx, h, board, company, listed[id])
		if err != nil {
			return NewJobs{}, err
		}
		if read == ukgNoRecord {
			if records == 0 {
				if empty++; empty >= ukgMaxEmptyFirst {
					return NewJobs{}, fail.Shapef("UKG opportunity pages have no CandidateOpportunityDetail record: %s", company)
				}
			}
			continue
		}
		records++
		if read == ukgJob {
			jobs = append(jobs, p)
		}
	}
	return NewJobs{Jobs: jobs, Unchanged: unchanged, Partial: !complete, More: more}, nil
}

// ukgList reads every listed opportunity by id (in the list's order); complete
// when the pages reached the total the first one stated.
func ukgList(ctx context.Context, h *fetch.Client, board string) ([]string, map[string]ukgOpportunity, bool, error) {
	var ids []string
	listed := map[string]ukgOpportunity{}
	total := 0.0
	for page := 0; page < ukgMaxPages; page++ {
		body := map[string]any{
			"opportunitySearch": map[string]any{
				"Top":         ukgPageSize,
				"Skip":        page * ukgPageSize,
				"QueryString": "",
				"OrderBy":     []any{map[string]any{"Value": "postedDateDesc", "PropertyName": "PostedDate", "Ascending": false}},
				"Filters":     []any{},
			},
			"matchCriteria": map[string]any{
				"PreferredJobs": []any{}, "Educations": []any{}, "LicenseAndCertifications": []any{},
				"Skills": []any{}, "hasNoLicenses": false, "SkippedSkills": []any{},
			},
		}
		b, _ := json.Marshal(body)
		var data struct {
			Opportunities json.RawMessage `json:"opportunities"`
			TotalCount    any             `json:"totalCount"`
		}
		if err := h.JSON(ctx, board+"/JobBoardView/LoadSearchResults", &data, fetch.Gap(ukgGap), fetch.Post("application/json; charset=utf-8", b)); err != nil {
			return nil, nil, false, err
		}
		items, err := text.List[ukgOpportunity](data.Opportunities, "UKG opportunities")
		if err != nil {
			return nil, nil, false, err
		}
		if page == 0 {
			n, ok := data.TotalCount.(float64)
			if !ok {
				return nil, nil, false, fail.Shapef("UKG search results without totalCount")
			}
			total = n
		}
		for _, o := range items {
			if strings.TrimSpace(o.ID) == "" {
				continue
			}
			if _, dup := listed[o.ID]; !dup {
				ids = append(ids, o.ID)
			}
			listed[o.ID] = o
		}
		if len(items) < ukgPageSize || float64(len(listed)) >= total {
			break
		}
	}
	return ids, listed, float64(len(listed)) >= total, nil
}

// ukgRead says what a job's page gave.
type ukgRead int

const (
	ukgGone     ukgRead = iota // closed since the list was read (404, marked closed, no title)
	ukgNoRecord                // a page without a record: gone, or changed shape
	ukgJob
)

// ukgReadDetail is one job from its page's record.
func ukgReadDetail(ctx context.Context, h *fetch.Client, board, company string, listed ukgOpportunity) (job.Posting, ukgRead, error) {
	pageURL := board + "/OpportunityDetail?opportunityId=" + listed.ID
	html, err := h.Text(ctx, pageURL, fetch.Gap(ukgGap), fetch.Header("Accept", "text/html"))
	if err != nil {
		if fail.Is404(err) {
			return job.Posting{}, ukgGone, nil
		}
		return job.Posting{}, 0, err
	}
	m := ukgRecord.FindStringSubmatch(html)
	if m == nil {
		return job.Posting{}, ukgNoRecord, nil
	}
	var d ukgDetail
	if err := fetch.Decode([]byte(m[1]), &d, "UKG CandidateOpportunityDetail "+pageURL); err != nil {
		return job.Posting{}, 0, err
	}
	if d.OpportunityIsClosed {
		return job.Posting{}, ukgGone, nil
	}
	title := ukgFirst(d.Title, listed.Title)
	if title == "" {
		return job.Posting{}, ukgGone, nil
	}
	locations := d.Locations
	if locations == nil { // null or left out: the list's (an empty list says none)
		locations = listed.Locations
	}
	p := job.Posting{
		Source:               job.UKG,
		Company:              company,
		Identifier:           listed.ID,
		Title:                title,
		Description:          text.HTMLToText(d.Description),
		URL:                  pageURL,
		ApplyURL:             board + "/OpportunityApply?opportunityId=" + listed.ID,
		DatePosted:           ukgFirst(d.PostedDate, listed.PostedDate),
		BaseSalary:           ukgPay(d),
		JobLocation:          ukgPlaces(locations),
		OccupationalCategory: ukgFirst(d.JobCategoryName, listed.JobCategoryName),
	}
	if d.FullTime != nil {
		p.EmploymentType = []job.EmploymentType{job.PartTime}
		if *d.FullTime {
			p.EmploymentType = []job.EmploymentType{job.FullTime}
		}
	}
	if n := text.Num(d.HoursPerWeek); n > 0 {
		p.WorkHours = strconv.FormatFloat(n, 'f', -1, 64) + " hours/week"
	}
	if d.JobLocationType != nil {
		p.WorkplaceType = ukgWorkplace[*d.JobLocationType]
	}
	return p, ukgJob, nil
}

// ukgFirst is the first value that isn't blank, trimmed.
func ukgFirst(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// ukgPlaces reads places by city, state code and country name (the country
// code is ISO alpha-3: "USA", "CRI"), each once.
func ukgPlaces(locations []ukgLocation) []job.Place {
	out := []job.Place{}
	seen := map[job.Place]bool{}
	for _, l := range locations {
		a := l.Address
		if a == nil {
			continue
		}
		p := job.Place{AddressLocality: strings.TrimSpace(a.City)}
		if a.State != nil {
			p.AddressRegion = ukgFirst(a.State.Code, a.State.Name)
		}
		if a.Country != nil {
			p.AddressCountry = strings.TrimSpace(a.Country.Name)
		}
		if p == (job.Place{}) || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// ukgPay is the pay the record states: a yearly or hourly range, else a
// visible pay range (its unit unstated). As written: normalize cleans it.
func ukgPay(d ukgDetail) *job.Salary {
	currency := ukgFirst(d.CompensationCurrencyCode, d.PayRangeCurrencyCode)
	pay := func(lo, hi any, unit job.SalaryUnit) *job.Salary {
		return (&job.Salary{Currency: currency, MinValue: text.Num(lo), MaxValue: text.Num(hi), UnitText: unit}).Clean()
	}
	if s := pay(d.CompensationAnnualMinimum, d.CompensationAnnualMaximum, job.Year); s != nil {
		return s
	}
	if s := pay(d.CompensationHourlyMinimum, d.CompensationHourlyMaximum, job.Hour); s != nil {
		return s
	}
	if d.PayRangeVisible && d.PayRange != nil {
		return pay(d.PayRange.PayRangeMinimum, d.PayRange.PayRangeMaximum, "")
	}
	return nil
}
