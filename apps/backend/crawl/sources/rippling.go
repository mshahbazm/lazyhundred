package sources

// Rippling: boards at ats.rippling.com/{slug}/jobs, read through the JSON the
// board's own pages use. A paged list (one row per job and place: places and
// remote/on-site live here), then one request per job for its text; a
// scheduled check fetches the text only for jobs we don't have yet (FetchNew).
//
//	GET https://ats.rippling.com/api/v2/board/{slug}/jobs?page=N&pageSize=100
//	GET https://ats.rippling.com/api/v1/board/{slug}/jobs/{uuid}
//
// robots.txt disallows only /internal/.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	ripplingBase = "https://ats.rippling.com"
	// Every board shares this one host; no published limit, so one request a second.
	ripplingGap = time.Second
	// Every company shares that host and its pacing: more than two at once only
	// wait, holding slots other ATSs need (per crawler process).
	ripplingMaxInFlight = 2
	ripplingPage        = 100
	// A sanity cap on one board's list rows (Rippling's own: ~740 rows for ~420 jobs).
	ripplingMaxRows = 20_000
	// One detail request per new job: a check fetches at most this many and leaves the rest for the next check.
	ripplingMaxDetails = 200
)

var ripplingWordChar = regexp.MustCompile(`\w`)

var rippling = register(&Source{
	ID:           job.Rippling,
	GlobalJobIDs: true,
	Gap:          ripplingGap,
	MaxInFlight:  ripplingMaxInFlight,
	Validate:     text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		got, err := ripplingFetchNew(ctx, h, company, IDs{}, 0)
		return got.Jobs, err
	},
	FetchNew: ripplingFetchNew,
})

// ripplingPlace is one of a job's places, as a list row gives it.
type ripplingPlace struct {
	Name          string `json:"name"`
	Country       string `json:"country"`
	CountryCode   string `json:"countryCode"`
	State         string `json:"state"`
	City          string `json:"city"`
	WorkplaceType string `json:"workplaceType"`
}

// ripplingRow is one list row: one job in one place.
type ripplingRow struct {
	ID        any             `json:"id"`
	Name      any             `json:"name"`
	Locations []ripplingPlace `json:"locations"`
	Language  any             `json:"language"`
}

type ripplingPay struct {
	Currency   string `json:"currency"`
	Frequency  string `json:"frequency"`
	RangeStart any    `json:"rangeStart"`
	RangeEnd   any    `json:"rangeEnd"`
}

// ripplingDetail is one job's record.
type ripplingDetail struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description *struct {
		Company string `json:"company"`
		Role    string `json:"role"`
	} `json:"description"`
	WorkLocations []string `json:"workLocations"`
	Department    *struct {
		Name string `json:"name"`
	} `json:"department"`
	EmploymentType *struct {
		Label string `json:"label"`
		ID    string `json:"id"`
	} `json:"employmentType"`
	CreatedOn       string        `json:"createdOn"`
	PayRangeDetails []ripplingPay `json:"payRangeDetails"`
	CompanyName     string        `json:"companyName"`
	Board           *struct {
		BoardURL string `json:"boardURL"`
	} `json:"board"`
}

// ripplingListed is one job, with every place the list gave it.
type ripplingListed struct {
	name     string
	places   []ripplingPlace
	language string
}

func ripplingFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	slug := url.PathEscape(company)
	ids, listed, complete, err := ripplingList(ctx, h, slug)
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
	take, more := DetailTurn(fresh, ripplingMaxDetails, maxDetails)
	var jobs []job.Posting
	for _, id := range take {
		var d ripplingDetail
		if err := h.JSON(ctx, fmt.Sprintf("%s/api/v1/board/%s/jobs/%s", ripplingBase, slug, url.PathEscape(id)), &d, fetch.Gap(ripplingGap)); err != nil {
			if fail.Is404(err) {
				continue // closed between the list and now: skip it
			}
			return NewJobs{}, err
		}
		if p, ok := mapRippling(company, id, d, listed[id]); ok {
			jobs = append(jobs, p)
		}
	}
	// Jobs past ripplingMaxDetails are new (never stored), so a complete list
	// still says which stored jobs closed; More has the crawler come back for them soon.
	return NewJobs{Jobs: jobs, Unchanged: unchanged, Partial: !complete, More: more}, nil
}

// ripplingList reads every job on the board, by id (in the board's order);
// complete = every row the first page promised was read.
func ripplingList(ctx context.Context, h *fetch.Client, slug string) ([]string, map[string]*ripplingListed, bool, error) {
	var ids []string
	listed := map[string]*ripplingListed{}
	total := -1.0
	rows := 0
	for page := 0; rows < ripplingMaxRows; page++ {
		var p struct {
			Items      json.RawMessage `json:"items"`
			TotalItems *float64        `json:"totalItems"`
		}
		if err := h.JSON(ctx, fmt.Sprintf("%s/api/v2/board/%s/jobs?page=%d&pageSize=%d", ripplingBase, slug, page, ripplingPage), &p, fetch.Gap(ripplingGap)); err != nil {
			return nil, nil, false, err
		}
		// A changed shape (or an error answered as 200) must fail the check, not read as "no jobs".
		items, err := text.List[ripplingRow](p.Items, "Rippling board job list "+slug)
		if err != nil {
			return nil, nil, false, err
		}
		// Only the first page's count: a job closed during the read pulls the
		// rest up and a row is skipped, so the rows come up short of it. No
		// count: complete can't be told, so the list is partial.
		if total < 0 {
			total = math.Inf(1)
			if p.TotalItems != nil {
				total = *p.TotalItems
			}
		}
		rows += len(items)
		for _, r := range items {
			id := text.Str(r.ID)
			if id == "" {
				continue
			}
			l := listed[id]
			if l == nil {
				l = &ripplingListed{name: text.Str(r.Name), language: text.Str(r.Language)}
				listed[id] = l
				ids = append(ids, id)
			}
			l.places = append(l.places, r.Locations...)
		}
		// Read to the end (a short page), not to the count: a job opened during the read pushes the last row further down.
		if len(items) < ripplingPage {
			return ids, listed, float64(rows) >= total, nil
		}
	}
	return ids, listed, false, nil
}

var ripplingWorkplace = map[string]job.WorkplaceType{"ON_SITE": job.Onsite, "HYBRID": job.Hybrid, "REMOTE": job.Remote}

func mapRippling(company, id string, d ripplingDetail, listed *ripplingListed) (job.Posting, bool) {
	if listed == nil {
		listed = &ripplingListed{}
	}
	title := strings.TrimSpace(d.Name)
	if title == "" {
		title = listed.name
	}
	if title == "" {
		return job.Posting{}, false
	}
	places := []job.Place{}
	if len(listed.places) > 0 {
		for _, l := range listed.places {
			country := strings.ToUpper(strings.TrimSpace(l.CountryCode))
			if country == "" {
				country = strings.TrimSpace(l.Country)
			}
			if p := (job.Place{AddressLocality: strings.TrimSpace(l.City), AddressRegion: strings.TrimSpace(l.State), AddressCountry: country}); p != (job.Place{}) {
				places = append(places, p)
			}
		}
	} else {
		for _, l := range d.WorkLocations {
			if l = strings.TrimSpace(l); l != "" {
				places = append(places, job.Place{AddressLocality: l})
			}
		}
	}
	var description []string
	if d.Description != nil {
		for _, s := range []string{text.HTMLToText(d.Description.Company), text.HTMLToText(d.Description.Role)} {
			if s != "" {
				description = append(description, s)
			}
		}
	}
	u := strings.TrimSpace(d.URL)
	if u == "" {
		u = fmt.Sprintf("%s/%s/jobs/%s", ripplingBase, url.PathEscape(company), url.PathEscape(id))
	}
	p := job.Posting{
		Source:      job.Rippling,
		Company:     company,
		Identifier:  id,
		Title:       title,
		Description: strings.Join(description, "\n\n"),
		URL:         u,
		DatePosted:  strings.TrimSpace(d.CreatedOn),
		HiringOrganization: job.Organization{
			Name: strings.TrimSpace(d.CompanyName),
		},
		BaseSalary:  ripplingSalary(d.PayRangeDetails),
		JobLocation: places,
	}
	// boardURL is the employer's careers page when it has one, else the Rippling board (not a website: dropped on save).
	if d.Board != nil {
		p.HiringOrganization.SameAs = strings.TrimSpace(d.Board.BoardURL)
	}
	// id is the readable label ("Salaried, full-time"), label the code ("SALARIED_FT").
	if d.EmploymentType != nil {
		p.EmploymentType = rules.EmploymentTypeFromLabel(d.EmploymentType.ID)
		if p.EmploymentType == nil {
			p.EmploymentType = rules.EmploymentTypeFromLabel(d.EmploymentType.Label)
		}
	}
	// A board without departments names each job's "-".
	if d.Department != nil && ripplingWordChar.MatchString(d.Department.Name) {
		p.OccupationalCategory = strings.TrimSpace(d.Department.Name)
	}
	// One workplace type for the job only when every place says the same.
	for i, l := range listed.places {
		w := ripplingWorkplace[l.WorkplaceType]
		if i == 0 {
			p.WorkplaceType = w
		} else if w != p.WorkplaceType {
			p.WorkplaceType = ""
			break
		}
	}
	if listed.language != "" {
		p.Language = strings.ToLower(strings.SplitN(listed.language, "-", 2)[0])
	}
	return p, true
}

// ripplingSalary is the pay range over the job's places (one per place or
// country), in the first range's currency and unit.
func ripplingSalary(ranges []ripplingPay) *job.Salary {
	if len(ranges) == 0 {
		return nil
	}
	first := ranges[0]
	unit := rules.UnitOf(first.Frequency)
	currency := rules.CurrencyOf(first.Currency)
	if unit == "" || currency == "" {
		return nil
	}
	var lo, hi float64
	for _, r := range ranges {
		if r.Frequency != first.Frequency || rules.CurrencyOf(r.Currency) != currency {
			continue
		}
		if n := text.Num(r.RangeStart); n > 0 && (lo == 0 || n < lo) {
			lo = n
		}
		if n := text.Num(r.RangeEnd); n > hi {
			hi = n
		}
	}
	return (&job.Salary{Currency: currency, UnitText: unit, MinValue: lo, MaxValue: hi}).Clean()
}
