package sources

// Lever: one request returns every published posting with its full text.
//
//	GET https://api.lever.co/v0/postings/{slug}?mode=json
//
// The company id is the slug in jobs.lever.co/{slug}. Companies hosted in
// Lever's EU region are written "eu:{slug}" (jobs.eu.lever.co/{slug}).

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

// api.lever.co is shared by every Lever customer.
const leverGap = 500 * time.Millisecond

var leverWorkplace = map[string]job.WorkplaceType{"remote": job.Remote, "hybrid": job.Hybrid, "onsite": job.Onsite}

// leverBoard splits "eu:acme" into the EU API host and "acme".
func leverBoard(company string) (host, slug string) {
	if s, ok := strings.CutPrefix(company, "eu:"); ok {
		return "api.eu.lever.co", s
	}
	return "api.lever.co", company
}

var _ = register(&Source{
	ID:           job.Lever,
	GlobalJobIDs: true,
	Gap:          leverGap,
	// Two API hosts (US, EU) for every company, one limit: a few at once keep them busy.
	MaxInFlight: 4,
	// One request for the list, and the API answers If-None-Match with 304.
	OneRequest: true,
	Validate: func(company string) error {
		_, slug := leverBoard(company)
		return text.CheckSlug(slug)
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		host, slug := leverBoard(company)
		var raw json.RawMessage
		if err := h.JSON(ctx, "https://"+host+"/v0/postings/"+url.PathEscape(slug)+"?mode=json", &raw, fetch.Gap(leverGap)); err != nil {
			return nil, err
		}
		list, err := text.List[leverPosting](raw, "Lever postings")
		if err != nil {
			return nil, err
		}
		out := make([]job.Posting, len(list))
		for i, p := range list {
			out[i] = p.posting(company)
		}
		return out, nil
	},
	// The hosted board's header logo, which links the company's site (else its footer's "Home Page" link).
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite, GivesLogo},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			host, slug := leverBoard(company)
			page := "https://" + strings.Replace(host, "api.", "jobs.", 1) + "/" + url.PathEscape(slug)
			html, err := h.Text(ctx, page, fetch.Gap(site.PageGap))
			if err != nil {
				return AtsProfile{}, err
			}
			var p AtsProfile
			links := site.CompanyLinks(html)
			for _, a := range links {
				if leverHeaderLogo.MatchString(a.Attrs) {
					p.Website = a.Href
					break
				}
			}
			if p.Website == "" {
				for _, a := range links {
					if leverHomePage.MatchString(a.Text) {
						p.Website = a.Href
						break
					}
				}
			}
			if m := leverLogoImg.FindStringSubmatch(html); m != nil {
				p.Logo = text.DecodeEntities(m[1])
			}
			return p, nil
		},
	},
})

var (
	leverHeaderLogo = regexp.MustCompile(`\bmain-header-logo\b`)
	leverHomePage   = regexp.MustCompile(`(?i)home ?page`)
	leverLogoImg    = regexp.MustCompile(`(?i)<a\b[^>]*\bmain-header-logo\b[^>]*>\s*<img\b[^>]*\bsrc\s*=\s*["'](https:[^"']+)["']`)
	leverBullet     = regexp.MustCompile(`(?m)^[•·▪]\s*`)
)

type leverPosting struct {
	ID               string `json:"id"`
	Text             string `json:"text"`
	Description      string `json:"description"`
	DescriptionPlain string `json:"descriptionPlain"`
	Lists            []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	} `json:"lists"`
	Additional string `json:"additional"`
	Categories struct {
		Commitment   string   `json:"commitment"`
		Department   string   `json:"department"`
		Team         string   `json:"team"`
		Location     *string  `json:"location"`
		AllLocations []string `json:"allLocations"`
	} `json:"categories"`
	// ISO country code of the primary location.
	Country       string `json:"country"`
	WorkplaceType string `json:"workplaceType"`
	SalaryRange   *struct {
		Min      any    `json:"min"`
		Max      any    `json:"max"`
		Currency string `json:"currency"`
		Interval string `json:"interval"`
	} `json:"salaryRange"`
	CreatedAt float64 `json:"createdAt"`
	HostedURL string  `json:"hostedUrl"`
	ApplyURL  string  `json:"applyUrl"`
}

func (p leverPosting) posting(company string) job.Posting {
	c := p.Categories
	out := job.Posting{
		Source:               job.Lever,
		Company:              company,
		Identifier:           p.ID,
		Title:                strings.TrimSpace(p.Text),
		Description:          p.describe(),
		URL:                  p.HostedURL,
		ApplyURL:             strings.TrimSpace(p.ApplyURL),
		EmploymentType:       rules.EmploymentTypeFromLabel(c.Commitment),
		OccupationalCategory: firstOf(strings.TrimSpace(c.Department), strings.TrimSpace(c.Team)),
		WorkplaceType:        leverWorkplace[p.WorkplaceType],
	}
	if p.CreatedAt != 0 {
		out.DatePosted = isoMillis(time.UnixMilli(int64(p.CreatedAt)))
	}
	if s := p.SalaryRange; s != nil {
		out.BaseSalary = (&job.Salary{
			Currency: strings.TrimSpace(s.Currency),
			MinValue: text.Num(s.Min),
			MaxValue: text.Num(s.Max),
			UnitText: rules.UnitOf(s.Interval),
		}).Clean()
	}
	// The posting's country belongs to the primary location only.
	primary := ""
	if c.Location != nil {
		primary = *c.Location
	}
	locations := c.AllLocations
	if len(locations) == 0 {
		locations = []string{primary}
	}
	for _, l := range locations {
		locality := strings.TrimSpace(l)
		if locality == "" {
			continue
		}
		pl := job.Place{AddressLocality: locality}
		if c.Location != nil && l == primary {
			pl.AddressCountry = strings.TrimSpace(p.Country)
		}
		out.JobLocation = append(out.JobLocation, pl)
	}
	return out
}

// describe is the intro, then each list under a "## " heading, then the closing section.
func (p leverPosting) describe() string {
	var parts []string
	add := func(s string) {
		if s != "" {
			parts = append(parts, s)
		}
	}
	add(firstOf(text.HTMLToText(p.Description), strings.TrimSpace(p.DescriptionPlain)))
	for _, l := range p.Lists {
		// Lever lists are often "<p>• item</p>" rather than <li>: make them tight "- " bullets.
		body := tightBullets(leverBullet.ReplaceAllString(text.HTMLToText(l.Content), "- "))
		var section []string
		if t := strings.TrimSpace(l.Text); t != "" {
			section = append(section, "## "+t)
		}
		if body != "" {
			section = append(section, body)
		}
		add(strings.Join(section, "\n\n"))
	}
	add(text.HTMLToText(p.Additional))
	return strings.Join(parts, "\n\n")
}

// tightBullets drops the blank line between two "- " bullets.
func tightBullets(s string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0:0]
	for i, l := range lines {
		if l == "" && i > 0 && i+1 < len(lines) && strings.HasPrefix(lines[i-1], "- ") && strings.HasPrefix(lines[i+1], "- ") {
			continue
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n")
}
