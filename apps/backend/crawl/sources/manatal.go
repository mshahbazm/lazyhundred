package sources

// Manatal: the career-page API pages its jobs (follow `next`); one more request
// gives the company's name, logo and website.
//
//	GET https://open.api.manatal.com/open/v3/career-page/{slug}/
//	GET https://open.api.manatal.com/open/v3/career-page/{slug}/jobs/?page_size=100
//
// The company id is the slug in careers-page.com/{slug}.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	// open.api.manatal.com is shared by every Manatal customer, and a company can take several pages.
	manatalGap = time.Second
	manatalAPI = "https://open.api.manatal.com/open/v3/career-page/"
	// The API's largest page (a bigger page_size still gets 100).
	manatalPageSize = 100
	// A safety stop, well past the biggest board (Mercor: 20,052 jobs, 201
	// pages, 2026-12-09). A board that reaches it is read in part (FetchNew's
	// Partial), so the jobs past it stay open.
	manatalMaxPages = 500
)

var manatal = register(&Source{
	ID:           job.Manatal,
	GlobalJobIDs: true,
	Gap:          manatalGap,
	// One API host for every company: a few at once keep it busy.
	MaxInFlight: 2,
	Validate:    text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		got, err := manatalFetchAll(ctx, h, company)
		return got.Jobs, err
	},
	// Every job comes with its text, so nothing is skipped: FetchNew is here to say when the list was read in part.
	FetchNew: func(ctx context.Context, h *fetch.Client, company string, _ Known, _ int) (NewJobs, error) {
		return manatalFetchAll(ctx, h, company)
	},
	// The pages alone (not the company's details), until every wanted id was seen.
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, wanted Known) ([]string, bool, error) {
		jobs, partial, err := manatalReadJobs(ctx, h, company, wanted)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, len(jobs))
		for i, j := range jobs {
			ids[i] = j.Hash
		}
		return ids, partial, nil
	},
})

// manatalJob is one job in the API's list.
type manatalJob struct {
	Hash         string `json:"hash"`
	PositionName string `json:"position_name"`
	Description  string `json:"description"`
	// The department, despite the name.
	OrganizationName string `json:"organization_name"`
	City             string `json:"city"`
	State            string `json:"state"`
	Country          string `json:"country"`
	IsRemote         bool   `json:"is_remote"`
	ContractDetails  string `json:"contract_details"`
	IsSalaryVisible  bool   `json:"is_salary_visible"`
	CurrencyCode     string `json:"currency_code"`
	SalaryMin        any    `json:"salary_min"` // a numeric string
	SalaryMax        any    `json:"salary_max"`
}

// manatalOrg is the career page's company.
type manatalOrg struct {
	Name    string `json:"name"`
	Logo    string `json:"logo"`
	Website string `json:"website"`
}

func manatalBoard(company string) string { return manatalAPI + url.PathEscape(company) + "/" }

func manatalFetchAll(ctx context.Context, h *fetch.Client, company string) (NewJobs, error) {
	var org manatalOrg
	if err := h.JSON(ctx, manatalBoard(company), &org, fetch.Gap(manatalGap)); err != nil {
		return NewJobs{}, err
	}
	jobs, partial, err := manatalReadJobs(ctx, h, company, nil)
	if err != nil {
		return NewJobs{}, err
	}
	return NewJobs{Jobs: mapManatal(company, org, jobs), Partial: partial}, nil
}

// manatalReadJobs reads every page of the board's jobs; with wanted, until
// every one of those was seen (then partial). Read whole only when the last
// page said there is no next one: a `next` off this board (never followed),
// past the page cap or after the wanted ids leaves the rest unread.
func manatalReadJobs(ctx context.Context, h *fetch.Client, company string, wanted Known) ([]manatalJob, bool, error) {
	base := manatalBoard(company)
	missing := joinMissing(wanted)
	var jobs []manatalJob
	next := fmt.Sprintf("%sjobs/?page_size=%d", base, manatalPageSize)
	// Only pages of this same board are followed.
	for page := 0; strings.HasPrefix(next, base) && page < manatalMaxPages; page++ {
		var answer struct {
			Next    *string         `json:"next"`
			Results json.RawMessage `json:"results"`
		}
		if err := h.JSON(ctx, next, &answer, fetch.Gap(manatalGap)); err != nil {
			return nil, false, err
		}
		got, err := text.List[manatalJob](answer.Results, "Manatal jobs")
		if err != nil {
			return nil, false, err
		}
		jobs = append(jobs, got...)
		next = ""
		if answer.Next != nil {
			next = *answer.Next
		}
		for _, j := range got {
			delete(missing, j.Hash)
		}
		if missing != nil && len(missing) == 0 {
			break
		}
	}
	return jobs, next != "", nil
}

func mapManatal(company string, org manatalOrg, jobs []manatalJob) []job.Posting {
	out := make([]job.Posting, 0, len(jobs))
	for _, j := range jobs {
		u := "https://www.careers-page.com/" + url.PathEscape(company) + "/job/" + j.Hash
		p := job.Posting{
			Source:      job.Manatal,
			Company:     company,
			Identifier:  j.Hash,
			Title:       strings.TrimSpace(j.PositionName),
			Description: text.HTMLToText(j.Description),
			URL:         u,
			ApplyURL:    u + "/apply",
			HiringOrganization: job.Organization{
				Name:   strings.TrimSpace(org.Name),
				SameAs: strings.TrimSpace(org.Website),
				Logo:   strings.TrimSpace(org.Logo),
			},
			EmploymentType:       rules.EmploymentTypeFromLabel(j.ContractDetails),
			JobLocation:          []job.Place{},
			OccupationalCategory: strings.TrimSpace(j.OrganizationName),
		}
		// No pay period is given, so UnitText stays unknown.
		if j.IsSalaryVisible {
			p.BaseSalary = (&job.Salary{Currency: strings.TrimSpace(j.CurrencyCode), MinValue: text.Num(j.SalaryMin), MaxValue: text.Num(j.SalaryMax)}).Clean()
		}
		if pl := (job.Place{AddressLocality: strings.TrimSpace(j.City), AddressRegion: strings.TrimSpace(j.State), AddressCountry: strings.TrimSpace(j.Country)}); pl != (job.Place{}) {
			p.JobLocation = append(p.JobLocation, pl)
		}
		// false or null only means "not marked remote": leave it to the text.
		if j.IsRemote {
			p.WorkplaceType = job.Remote
		}
		out = append(out, p)
	}
	return out
}
