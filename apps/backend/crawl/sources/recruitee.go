package sources

// Recruitee: one request returns every published offer with its full text.
//
//	GET https://{slug}.recruitee.com/api/offers/
//
// The company id is the subdomain in {slug}.recruitee.com.
// A job's link is its page there ({slug}.recruitee.com/o/{offer slug}), not
// the offer's careers_url: that is on the company's own careers domain when
// it has one, and a domain let go stays in it (decircletalentpartner's 252
// offers on talent.makerdao.network, gone from DNS, 2026-12-09). The
// recruitee.com page forwards to a live careers domain and serves the job
// itself otherwise.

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

// Every company is a subdomain of recruitee.com on one backend.
const recruiteeGap = time.Second

var _ = register(&Source{
	ID:           job.Recruitee,
	GlobalJobIDs: true,
	Gap:          recruiteeGap,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey), a couple at once.
	PaceByDomain: true,
	MaxInFlight:  2,
	Validate:     text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		offers, err := recruiteeOffers(ctx, h, company)
		if err != nil {
			return nil, err
		}
		out := make([]job.Posting, len(offers))
		for i, o := range offers {
			out[i] = o.posting(company)
		}
		return out, nil
	},
	// The domain most offers' careers_url is on (jobs.channable.com →
	// channable.com; BareDomain refuses recruitee.com), only when its label
	// names this company (DomainNamesBoard). A domain a talent agency's offers
	// point at (decircletalentpartner → makerdao.network) isn't the board's website.
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			offers, err := recruiteeOffers(ctx, h, company)
			if err != nil {
				return AtsProfile{}, err
			}
			domains := make([]string, len(offers))
			names := make([]string, len(offers))
			for i, o := range offers {
				domains[i] = site.BareDomain(o.CareersURL)
				names[i] = strings.TrimSpace(o.CompanyName)
			}
			domain := site.MostCommon(domains)
			if domain == "" || !site.DomainNamesBoard(domain, company, site.MostCommon(names)) {
				return AtsProfile{}, nil
			}
			return AtsProfile{Website: "https://" + domain + "/"}, nil
		},
	},
})

func recruiteeBase(company string) string {
	return "https://" + strings.ToLower(company) + ".recruitee.com"
}

func recruiteeOffers(ctx context.Context, h *fetch.Client, company string) ([]recruiteeOffer, error) {
	var data struct {
		Offers json.RawMessage `json:"offers"`
	}
	if err := h.JSON(ctx, recruiteeBase(company)+"/api/offers/", &data, fetch.Gap(recruiteeGap)); err != nil {
		return nil, err
	}
	return text.List[recruiteeOffer](data.Offers, "Recruitee offers")
}

type recruiteeLocation struct {
	City        string `json:"city"`
	StateCode   string `json:"state_code"`
	CountryCode string `json:"country_code"`
}

type recruiteeOffer struct {
	ID                 numberOrText `json:"id"`
	Title              string       `json:"title"`
	Description        string       `json:"description"`
	Requirements       string       `json:"requirements"`
	Slug               string       `json:"slug"`
	CareersURL         string       `json:"careers_url"`
	PublishedAt        string       `json:"published_at"`
	CloseAt            string       `json:"close_at"`
	CompanyName        string       `json:"company_name"`
	Department         string       `json:"department"`
	EmploymentTypeCode string       `json:"employment_type_code"`
	Remote             bool         `json:"remote"`
	Hybrid             bool         `json:"hybrid"`
	OnSite             bool         `json:"on_site"`
	MinHoursPerWeek    any          `json:"min_hours_per_week"`
	MaxHoursPerWeek    any          `json:"max_hours_per_week"`
	Salary             *struct {
		Min      any    `json:"min"`
		Max      any    `json:"max"`
		Currency string `json:"currency"`
		Period   string `json:"period"`
	} `json:"salary"`
	recruiteeLocation
	Locations []recruiteeLocation `json:"locations"`
}

func (o recruiteeOffer) posting(company string) job.Posting {
	page := recruiteeBase(company) + "/o/" + url.PathEscape(o.Slug)
	var description []string
	// The ATS keeps "what you'll do" and "what you bring" in two fields; the careers page shows them in a row.
	for _, html := range []string{o.Description, o.Requirements} {
		if t := text.HTMLToText(html); t != "" {
			description = append(description, t)
		}
	}
	p := job.Posting{
		Source:             job.Recruitee,
		Company:            company,
		Identifier:         string(o.ID),
		Title:              strings.TrimSpace(o.Title),
		Description:        strings.Join(description, "\n\n"),
		URL:                page,
		ApplyURL:           page + "/c/new",
		DatePosted:         recruiteeDate(o.PublishedAt),
		ValidThrough:       recruiteeDate(o.CloseAt),
		HiringOrganization: job.Organization{Name: strings.TrimSpace(o.CompanyName)},
		// fulltime_permanent, parttime_fixed_term, internship...
		EmploymentType:       rules.EmploymentTypeFromLabel(o.EmploymentTypeCode),
		WorkHours:            recruiteeHours(text.Num(o.MinHoursPerWeek), text.Num(o.MaxHoursPerWeek)),
		OccupationalCategory: strings.TrimSpace(o.Department),
	}
	if s := o.Salary; s != nil {
		p.BaseSalary = (&job.Salary{
			Currency: strings.TrimSpace(s.Currency),
			MinValue: text.Num(s.Min),
			MaxValue: text.Num(s.Max),
			UnitText: rules.UnitOf(s.Period),
		}).Clean()
	}
	locations := o.Locations
	if len(locations) == 0 {
		locations = []recruiteeLocation{o.recruiteeLocation}
	}
	for _, l := range locations {
		pl := job.Place{AddressLocality: strings.TrimSpace(l.City), AddressRegion: strings.TrimSpace(l.StateCode), AddressCountry: strings.TrimSpace(l.CountryCode)}
		if pl != (job.Place{}) {
			p.JobLocation = append(p.JobLocation, pl)
		}
	}
	switch {
	case o.Remote:
		p.WorkplaceType = job.Remote
	case o.Hybrid:
		p.WorkplaceType = job.Hybrid
	case o.OnSite:
		p.WorkplaceType = job.Onsite
	}
	return p
}

// recruiteeHours words the offer's hours as rules.HoursFrom does, so both sources of hours read alike.
func recruiteeHours(lo, hi float64) string {
	switch {
	case lo == 0 && hi == 0:
		return ""
	case lo > 0 && hi > 0 && lo != hi:
		return jsNumber(lo) + "–" + jsNumber(hi) + " hours/week"
	case lo > 0:
		return jsNumber(lo) + " hours/week"
	}
	return jsNumber(hi) + " hours/week"
}

var recruiteeUTC = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}) (\d{2}:\d{2}:\d{2}) UTC$`)

// recruiteeDate: "2026-11-16 16:33:49 UTC" → "2026-11-16T16:33:49Z"; any other form as written.
func recruiteeDate(v string) string {
	s := strings.TrimSpace(v)
	if m := recruiteeUTC.FindStringSubmatch(s); m != nil {
		return m[1] + "T" + m[2] + "Z"
	}
	return s
}
