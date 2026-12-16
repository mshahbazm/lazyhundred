package sources

// Breezy HR: the list has no descriptions, so each job's page is read too.
//
//	GET https://{slug}.breezy.hr/json        every open job (title, type, location)
//	GET https://{slug}.breezy.hr/p/{id}      the job page: JobPosting JSON-LD, or the HTML description block

import (
	"context"
	"encoding/json"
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

// Every company is a subdomain of breezy.hr, but they share one backend.
const breezyGap = time.Second

var (
	breezyLDScript    = regexp.MustCompile(`(?i)<script[^>]*type="application/ld\+json"[^>]*>([\s\S]*?)</script>`)
	breezyDescription = regexp.MustCompile(`<div class="description">([\s\S]*?)<div class="apply-container"`)
	breezyClosingDiv  = regexp.MustCompile(`</div>\s*$`)
)

var breezy = register(&Source{
	ID: job.Breezy,
	// Job ids are Breezy-wide (hex ids), not per company.
	GlobalJobIDs: true,
	Gap:          breezyGap,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey), a couple at once.
	PaceByDomain: true,
	MaxInFlight:  2,
	Validate:     text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		base := breezyBoard(company)
		list, err := breezyList(ctx, h, company)
		if err != nil {
			return nil, err
		}
		var jobs []job.Posting
		// One at a time: the client paces the host anyway, and this keeps memory flat.
		for _, j := range list {
			page, err := h.Text(ctx, base+"/p/"+url.PathEscape(j.ID), fetch.Gap(breezyGap))
			if err != nil {
				if fail.Is404(err) {
					continue // closed between the list and now: skip it
				}
				return nil, err
			}
			jobs = append(jobs, mapBreezy(company, j, page))
		}
		return jobs, nil
	},
	// The list alone: the audit needs ids, not each job's page.
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, _ Known) ([]string, bool, error) {
		list, err := breezyList(ctx, h, company)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, len(list))
		for i, j := range list {
			ids[i] = j.ID
		}
		return ids, false, nil
	},
})

func breezyBoard(company string) string { return "https://" + strings.ToLower(company) + ".breezy.hr" }

type breezyNamed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type breezyLocation struct {
	City     string      `json:"city"`
	State    breezyNamed `json:"state"`
	Country  breezyNamed `json:"country"`
	IsRemote bool        `json:"is_remote"`
}

type breezyListed struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	URL           string           `json:"url"`
	PublishedDate string           `json:"published_date"`
	Type          breezyNamed      `json:"type"`
	Location      *breezyLocation  `json:"location"`
	Locations     []breezyLocation `json:"locations"`
	Department    string           `json:"department"`
	Company       struct {
		Name    string `json:"name"`
		LogoURL string `json:"logo_url"`
	} `json:"company"`
}

func breezyList(ctx context.Context, h *fetch.Client, company string) ([]breezyListed, error) {
	var raw json.RawMessage
	if err := h.JSON(ctx, breezyBoard(company)+"/json", &raw, fetch.Gap(breezyGap)); err != nil {
		return nil, err
	}
	return text.List[breezyListed](raw, "Breezy jobs")
}

func mapBreezy(company string, j breezyListed, page string) job.Posting {
	ld := breezyJobPostingLD(page)
	locations := j.Locations
	if len(locations) == 0 && j.Location != nil {
		locations = []breezyLocation{*j.Location}
	}
	var places []job.Place
	remote := false
	for _, l := range locations {
		p := job.Place{
			AddressLocality: strings.TrimSpace(l.City),
			AddressRegion:   workdayStr(l.State.ID, l.State.Name),
			AddressCountry:  workdayStr(l.Country.ID, l.Country.Name),
		}
		if p != (job.Place{}) {
			places = append(places, p)
		}
		remote = remote || l.IsRemote
	}
	org := breezyMap(ld["hiringOrganization"])
	description, said := ld["description"].(string)
	if !said {
		description = breezyDescriptionBlock(page)
	}
	out := job.Posting{
		Source:       job.Breezy,
		Company:      company,
		Identifier:   j.ID,
		Title:        strings.TrimSpace(j.Name),
		Description:  text.HTMLToText(description),
		URL:          j.URL,
		DatePosted:   strings.TrimSpace(j.PublishedDate),
		ValidThrough: text.Str(ld["validThrough"]),
		HiringOrganization: job.Organization{
			Name:   workdayStr(j.Company.Name, text.Str(org["name"])),
			SameAs: text.Str(org["sameAs"]),
			Logo:   workdayStr(j.Company.LogoURL, text.Str(org["logo"])),
		},
		EmploymentType:       rules.EmploymentTypeFromLabel(j.Type.Name),
		BaseSalary:           breezySalary(ld),
		JobLocation:          places,
		OccupationalCategory: strings.TrimSpace(j.Department),
	}
	// `is_remote: false` doesn't say onsite vs hybrid: leave it to the text.
	if remote {
		out.WorkplaceType = job.Remote
	}
	return out
}

// breezyJobPostingLD is the page's schema.org JobPosting (the first block typed
// exactly so), read loosely; nil when it has none.
func breezyJobPostingLD(html string) map[string]any {
	for _, m := range breezyLDScript.FindAllStringSubmatch(html, -1) {
		var data map[string]any
		if json.Unmarshal([]byte(m[1]), &data) != nil {
			continue // not a JSON object: ignore that block
		}
		if t, _ := data["@type"].(string); t == "JobPosting" {
			return data
		}
	}
	return nil
}

// breezyDescriptionBlock is the fallback: the `<div class="description">` the page renders, up to the apply buttons.
func breezyDescriptionBlock(html string) string {
	m := breezyDescription.FindStringSubmatch(html)
	if m == nil {
		return ""
	}
	return breezyClosingDiv.ReplaceAllString(m[1], "")
}

func breezyMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func breezySalary(ld map[string]any) *job.Salary {
	s := breezyMap(ld["baseSalary"])
	v := breezyMap(s["value"])
	unit, _ := v["unitText"].(string)
	return (&job.Salary{
		Currency: text.Str(s["currency"]),
		MinValue: text.Num(v["minValue"]),
		MaxValue: text.Num(v["maxValue"]),
		UnitText: rules.UnitOf(unit),
	}).Clean()
}
