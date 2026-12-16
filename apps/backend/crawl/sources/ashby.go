package sources

// Ashby: one request returns every listed job with its description and pay.
//
//	GET https://api.ashbyhq.com/posting-api/job-board/{slug}?includeCompensation=true
//
// The company id is the slug in jobs.ashbyhq.com/{slug}.

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/site"
	"app/crawl/text"
)

// api.ashbyhq.com is shared by every Ashby customer.
const ashbyGap = 500 * time.Millisecond

var (
	ashbyEmployment = map[string]job.EmploymentType{
		"FullTime":  job.FullTime,
		"PartTime":  job.PartTime,
		"Contract":  job.Contractor,
		"Intern":    job.Intern,
		"Temporary": job.Temporary,
	}
	ashbyWorkplace = map[string]job.WorkplaceType{"Remote": job.Remote, "Hybrid": job.Hybrid, "OnSite": job.Onsite}

	ashbyWebsite = regexp.MustCompile(`"publicWebsite"\s*:\s*"([^"]+)"`)
	ashbyLogo    = regexp.MustCompile(`"logoSquareImageUrl"\s*:\s*"(https:[^"]+)"`)
)

var _ = register(&Source{
	ID:           job.Ashby,
	GlobalJobIDs: true,
	Gap:          ashbyGap,
	// One API host for every company: a few at once keep it busy.
	MaxInFlight: 4,
	// One request for the list, and the API answers If-None-Match with 304.
	OneRequest: true,
	Validate:   text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		var data struct {
			Jobs json.RawMessage `json:"jobs"`
		}
		u := "https://api.ashbyhq.com/posting-api/job-board/" + url.PathEscape(company) + "?includeCompensation=true"
		if err := h.JSON(ctx, u, &data, fetch.Gap(ashbyGap)); err != nil {
			return nil, err
		}
		list, err := text.List[ashbyJob](data.Jobs, "Ashby jobs")
		if err != nil {
			return nil, err
		}
		var out []job.Posting
		for _, j := range list {
			if j.IsListed != nil && !*j.IsListed {
				continue
			}
			out = append(out, j.posting(company))
		}
		return out, nil
	},
	// Its hosted board page carries the organization's public website and its square logo.
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite, GivesLogo},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			html, err := h.Text(ctx, "https://jobs.ashbyhq.com/"+url.PathEscape(company), fetch.Gap(site.PageGap))
			if err != nil {
				return AtsProfile{}, err
			}
			var p AtsProfile
			if m := ashbyWebsite.FindStringSubmatch(html); m != nil {
				p.Website = m[1]
			}
			if m := ashbyLogo.FindStringSubmatch(html); m != nil {
				p.Logo = m[1]
			}
			return p, nil
		},
	},
})

type ashbyAddress struct {
	PostalAddress struct {
		AddressLocality string `json:"addressLocality"`
		AddressRegion   string `json:"addressRegion"`
		AddressCountry  string `json:"addressCountry"`
	} `json:"postalAddress"`
}

type ashbyComponent struct {
	CompensationType string `json:"compensationType"`
	Interval         string `json:"interval"`
	CurrencyCode     string `json:"currencyCode"`
	MinValue         any    `json:"minValue"`
	MaxValue         any    `json:"maxValue"`
}

type ashbyJob struct {
	ID                 string        `json:"id"`
	Title              string        `json:"title"`
	Department         string        `json:"department"`
	Team               string        `json:"team"`
	EmploymentType     string        `json:"employmentType"`
	Location           string        `json:"location"`
	Address            *ashbyAddress `json:"address"`
	SecondaryLocations []struct {
		Location string        `json:"location"`
		Address  *ashbyAddress `json:"address"`
	} `json:"secondaryLocations"`
	IsListed                               *bool  `json:"isListed"`
	IsRemote                               bool   `json:"isRemote"`
	WorkplaceType                          string `json:"workplaceType"`
	PublishedAt                            string `json:"publishedAt"`
	JobURL                                 string `json:"jobUrl"`
	ApplyURL                               string `json:"applyUrl"`
	DescriptionHTML                        string `json:"descriptionHtml"`
	ShouldDisplayCompensationOnJobPostings *bool  `json:"shouldDisplayCompensationOnJobPostings"`
	Compensation                           *struct {
		SummaryComponents []ashbyComponent `json:"summaryComponents"`
	} `json:"compensation"`
}

func (j ashbyJob) posting(company string) job.Posting {
	p := job.Posting{
		Source:               job.Ashby,
		Company:              company,
		Identifier:           j.ID,
		Title:                strings.TrimSpace(j.Title),
		Description:          text.HTMLToText(j.DescriptionHTML),
		URL:                  j.JobURL,
		ApplyURL:             strings.TrimSpace(j.ApplyURL),
		DatePosted:           strings.TrimSpace(j.PublishedAt),
		OccupationalCategory: firstOf(strings.TrimSpace(j.Department), strings.TrimSpace(j.Team)),
		// workplaceType is the precise one; isRemote alone is set on hybrid jobs too.
		WorkplaceType: ashbyWorkplace[j.WorkplaceType],
	}
	if p.WorkplaceType == "" && j.IsRemote && j.WorkplaceType == "" {
		p.WorkplaceType = job.Remote
	}
	if t, ok := ashbyEmployment[j.EmploymentType]; ok {
		p.EmploymentType = []job.EmploymentType{t}
	}
	if j.ShouldDisplayCompensationOnJobPostings == nil || *j.ShouldDisplayCompensationOnJobPostings {
		if j.Compensation != nil {
			p.BaseSalary = ashbySalary(j.Compensation.SummaryComponents)
		}
	}
	if pl, ok := ashbyPlace(j.Location, j.Address); ok {
		p.JobLocation = append(p.JobLocation, pl)
	}
	for _, l := range j.SecondaryLocations {
		if pl, ok := ashbyPlace(l.Location, l.Address); ok {
			p.JobLocation = append(p.JobLocation, pl)
		}
	}
	return p
}

// ashbySalary is the first salary component with a figure (equity and bonus components are other kinds).
func ashbySalary(components []ashbyComponent) *job.Salary {
	for _, c := range components {
		lo, hi := text.Num(c.MinValue), text.Num(c.MaxValue)
		if c.CompensationType == "Salary" && (lo > 0 || hi > 0) {
			return &job.Salary{Currency: strings.TrimSpace(c.CurrencyCode), MinValue: lo, MaxValue: hi, UnitText: rules.UnitOf(c.Interval)}
		}
	}
	return nil
}

// ashbyPlace is the structured address when there is one, else the label as free text.
func ashbyPlace(label string, address *ashbyAddress) (job.Place, bool) {
	if address != nil {
		a := address.PostalAddress
		p := job.Place{
			AddressLocality: strings.TrimSpace(a.AddressLocality),
			AddressRegion:   strings.TrimSpace(a.AddressRegion),
			AddressCountry:  strings.TrimSpace(a.AddressCountry),
		}
		if p != (job.Place{}) {
			return p, true
		}
	}
	if l := strings.TrimSpace(label); l != "" {
		return job.Place{AddressLocality: l}, true
	}
	return job.Place{}, false
}
