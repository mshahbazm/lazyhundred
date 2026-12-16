package sources

// Gem: one request returns every open job with its full text (a
// Greenhouse-like job board API); the board page names the company, which the
// API leaves out (read once, Profile, and kept as the board's name).
//
//	GET https://api.gem.com/job_board/v0/{slug}/job_posts/
//	GET https://jobs.gem.com/{slug}   (HTML; its og:title is "{Company} Careers"; 404 = the
//	                                   board is switched off, whatever the API still lists)
//
// The company id is the slug in jobs.gem.com/{slug} (some start with "-").
// robots.txt: api.gem.com answers 403 (no rules), jobs.gem.com 404 (no rules).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	// Every company shares api.gem.com.
	gemGap = time.Second
	// One API host for every company: past a few at once, more only queue on its gap.
	gemMaxInFlight = 3
)

var (
	gemSlug        = regexp.MustCompile(`(?i)^[a-z0-9_-][a-z0-9._-]{0,99}$`)
	gemOGTitle     = regexp.MustCompile(`(?i)<meta[^>]+property=["']og:title["'][^>]+content=["']([^"']*)["']`)
	gemTitleSuffix = regexp.MustCompile(`(?i)\s+(careers|jobs|open roles)$`)
	gemRemoteAfter = regexp.MustCompile(`(?i)\s*[-–,]\s*remote\s*$`)
	gemRemoteFirst = regexp.MustCompile(`(?i)^\s*remote\s*[-–,]?\s*`)
	gemUSAorUAE    = regexp.MustCompile(`(?i)^(usa|uae)$`)
)

var gem = register(&Source{
	ID:          job.Gem,
	Gap:         gemGap,
	MaxInFlight: gemMaxInFlight,
	Validate: func(company string) error {
		if !gemSlug.MatchString(company) {
			return fmt.Errorf("invalid Gem board slug: %q", company)
		}
		return nil
	},
	FetchJobs: gemFetchJobs,
	// The API leaves the company's name out; the board page has it ("11x.ai Careers" → "11x.ai").
	Profile: &Profile{
		Gives: []ProfileField{GivesName},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			html, err := h.Text(ctx, gemBoardPage(company), fetch.Gap(gemGap))
			if err != nil {
				return AtsProfile{}, err
			}
			title := ""
			if m := gemOGTitle.FindStringSubmatch(html); m != nil {
				title = m[1]
			}
			return AtsProfile{Name: strings.TrimSpace(gemTitleSuffix.ReplaceAllString(text.DecodeEntities(title), ""))}, nil
		},
	},
})

func gemBoardPage(company string) string { return "https://jobs.gem.com/" + url.PathEscape(company) }

type gemPlace struct {
	Name string `json:"name"`
}

// gemPost is one job in the API's list.
type gemPost struct {
	ID               json.RawMessage `json:"id"`
	Title            string          `json:"title"`
	Content          string          `json:"content"` // HTML
	AbsoluteURL      string          `json:"absolute_url"`
	FirstPublishedAt string          `json:"first_published_at"`
	CreatedAt        string          `json:"created_at"`
	EmploymentType   string          `json:"employment_type"`
	LocationType     string          `json:"location_type"` // remote, hybrid, in_office
	Location         *gemPlace       `json:"location"`
	Offices          []struct {
		Location *gemPlace `json:"location"`
	} `json:"offices"`
	Departments []struct {
		Name string `json:"name"`
	} `json:"departments"`
}

func gemFetchJobs(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
	var raw json.RawMessage
	if err := h.JSON(ctx, "https://api.gem.com/job_board/v0/"+url.PathEscape(company)+"/job_posts/", &raw, fetch.Gap(gemGap)); err != nil {
		return nil, err
	}
	posts, err := text.List[gemPost](raw, "Gem job_posts")
	if err != nil {
		return nil, err
	}
	// The API goes on listing a board's posts after the company switches its
	// board off (Polar moved to Ashby, 2025): its board page and every job page
	// then answer 404 (fail.NotFound). The board is gone.
	if len(posts) > 0 {
		if _, err := h.Text(ctx, gemBoardPage(company), fetch.Gap(gemGap)); err != nil {
			return nil, err
		}
	}
	return mapGem(company, posts), nil
}

var gemWorkplace = map[string]job.WorkplaceType{"remote": job.Remote, "hybrid": job.Hybrid, "in_office": job.Onsite}

func mapGem(company string, posts []gemPost) []job.Posting {
	var out []job.Posting
	for _, p := range posts {
		title := strings.TrimSpace(p.Title)
		u := strings.TrimSpace(p.AbsoluteURL)
		if title == "" || u == "" {
			continue
		}
		var labels []string
		if len(p.Offices) > 0 {
			for _, o := range p.Offices {
				if o.Location != nil {
					labels = append(labels, o.Location.Name)
				} else {
					labels = append(labels, "")
				}
			}
		} else if p.Location != nil {
			labels = []string{p.Location.Name}
		}
		places := []job.Place{}
		for _, l := range labels {
			if pl, ok := gemPlaceOf(l); ok {
				places = append(places, pl)
			}
		}
		posted := strings.TrimSpace(p.FirstPublishedAt)
		if posted == "" {
			posted = strings.TrimSpace(p.CreatedAt)
		}
		j := job.Posting{
			Source:      job.Gem,
			Company:     company,
			Identifier:  jsonIDText(p.ID),
			Title:       title,
			Description: text.HTMLToText(p.Content),
			URL:         u,
			DatePosted:  posted,
			// full_time, part_time, contract, internship…
			EmploymentType: rules.EmploymentTypeFromLabel(p.EmploymentType),
			JobLocation:    places,
			WorkplaceType:  gemWorkplace[strings.ToLower(strings.TrimSpace(p.LocationType))],
		}
		if len(p.Departments) > 0 {
			j.OccupationalCategory = strings.TrimSpace(p.Departments[0].Name)
		}
		out = append(out, j)
	}
	return out
}

// gemPlaceOf reads "New York, United States", "United States - Remote",
// "Remote" as a place (a bare "Remote" is none).
func gemPlaceOf(label string) (job.Place, bool) {
	name := strings.TrimSpace(gemRemoteFirst.ReplaceAllString(gemRemoteAfter.ReplaceAllString(label, ""), ""))
	if name == "" {
		return job.Place{}, false
	}
	parts := strings.Split(name, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	last := parts[len(parts)-1]
	// Only a full name counts: in "San Francisco, CA" the CA is California, not Canada.
	country := ""
	if utf8.RuneCountInString(last) > 3 || gemUSAorUAE.MatchString(last) {
		country = text.CountryCode(last)
	}
	if country == "" {
		return job.Place{AddressLocality: name}, true
	}
	return job.Place{AddressLocality: strings.TrimSpace(strings.Join(parts[:len(parts)-1], ", ")), AddressCountry: country}, true
}
