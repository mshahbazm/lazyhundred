package sources

// SmartRecruiters: a paged list, then one request per posting for its text.
// A scheduled check fetches the text only for postings we don't have yet
// (FetchNew); the rest are known by id and kept as stored.
//
//	GET https://api.smartrecruiters.com/v1/companies/{CompanyId}/postings?limit=100&offset=N
//	GET https://api.smartrecruiters.com/v1/companies/{CompanyId}/postings/{id}
//
// The company id is case-sensitive (BoschGroup), as in jobs.smartrecruiters.com/{CompanyId}.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/site"
	"app/crawl/text"
)

const (
	// One API host shared by every company. SmartRecruiters publishes 10
	// requests a second and 8 at once for its APIs (developers.smartrecruiters.com,
	// "Rate limiting"), nothing apart for this public Posting API, and sends no
	// rate-limit headers on it. A third of that: 2,484 requests over 12 minutes
	// at this pace (2026-12-09) all answered 200 in 0.23 s (p95 0.32 s). A 429
	// (or a 503 with Retry-After) pauses the host (fetch).
	srGap = 300 * time.Millisecond
	// Checks at once, per crawler process: the gap paces them all, and with
	// ~0.25 s answers at most two requests are ever open, well under 8; four
	// keep the gap filled while one check saves, and leave slots for other sites.
	srMaxInFlight = 4
	srPage        = 100
	// The list is cheap (100 a request): read it whole, up to a sanity cap. A
	// list past the cap is partial, so that company's jobs never close (the
	// check log says partial).
	srMaxListed = 10_000
	// One detail request per new posting on a shared host, so a check reads a
	// budget of postings' text (DetailTurn) and leaves the rest for the next
	// turn (More): a new company's first check costs a few requests (half of
	// SmartRecruiters' boards list 3 jobs or fewer), and a 4,000-job board
	// fills in over many turns instead of holding a slot for hours. The list
	// is read whole each turn, so the budget grows with it: list requests stay
	// at most a fifth of a check's.
	srDetailsPerCheck = 50
	srListShare       = 4
)

// srSections is the order the careers page shows a job ad's sections in.
var srSections = []string{"companyDescription", "jobDescription", "qualifications", "additionalInformation"}

// Only the levels that say one thing; "mid_senior_level" and "not_applicable" are left to the title.
var srSeniority = map[string]job.Seniority{
	"internship":  job.InternLevel,
	"entry_level": job.Entry,
	"director":    job.Executive,
	"executive":   job.Executive,
}

var (
	srNavLink   = regexp.MustCompile(`\bnav-link\b`)
	srRemoteTag = regexp.MustCompile(`(?i)^remote$`)
)

var _ = register(&Source{
	ID:           job.SmartRecruiters,
	GlobalJobIDs: true,
	Gap:          srGap,
	MaxInFlight:  srMaxInFlight,
	Validate:     text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		found, err := srFetchNew(ctx, h, company, IDs{}, 0)
		return found.Jobs, err
	},
	FetchNew: srFetchNew,
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, wanted Known) ([]string, bool, error) {
		list, complete, _, err := srList(ctx, h, company, wanted)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, len(list))
		for i, p := range list {
			ids[i] = string(p.ID)
		}
		return ids, !complete, nil
	},
	// Its careers page's header links the company website (the API has none).
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			html, err := h.Text(ctx, "https://careers.smartrecruiters.com/"+url.PathEscape(company), fetch.Gap(site.PageGap))
			if err != nil {
				return AtsProfile{}, err
			}
			for _, a := range site.CompanyLinks(html) {
				if srNavLink.MatchString(a.Attrs) {
					return AtsProfile{Website: a.Href}, nil
				}
			}
			return AtsProfile{}, nil
		},
	},
})

type srLabel struct {
	ID    numberOrText `json:"id"`
	Label string       `json:"label"`
}

type srPosting struct {
	ID           numberOrText `json:"id"`
	Name         string       `json:"name"`
	ReleasedDate string       `json:"releasedDate"`
	Company      struct {
		Name string `json:"name"`
	} `json:"company"`
	Location struct {
		City    string `json:"city"`
		Region  string `json:"region"`
		Country string `json:"country"`
		Remote  bool   `json:"remote"`
		Hybrid  bool   `json:"hybrid"`
	} `json:"location"`
	Industry         srLabel `json:"industry"`
	Department       srLabel `json:"department"`
	TypeOfEmployment srLabel `json:"typeOfEmployment"`
	ExperienceLevel  srLabel `json:"experienceLevel"`
}

type srDetail struct {
	srPosting
	PostingURL string `json:"postingUrl"`
	ApplyURL   string `json:"applyUrl"`
	JobAd      struct {
		Sections map[string]*struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		} `json:"sections"`
		// The sections' keys in the order the API wrote them (a Go map has none).
		order []string
	} `json:"jobAd"`
}

func srPostingsURL(company string) string {
	return "https://api.smartrecruiters.com/v1/companies/" + url.PathEscape(company) + "/postings"
}

// srList reads the list page by page, to its end or (wanted given) until
// every id in wanted was seen; complete is false then, or past srMaxListed.
func srList(ctx context.Context, h *fetch.Client, company string, wanted Known) (list []srPosting, complete bool, pages int, err error) {
	base := srPostingsURL(company)
	// Only a set we can count tells when every wanted id was seen.
	var missing map[string]bool
	if ids, ok := wanted.(IDs); ok {
		missing = make(map[string]bool, len(ids))
		for id, in := range ids {
			if in {
				missing[id] = true
			}
		}
	}
	for len(list) < srMaxListed {
		pages++
		var page struct {
			TotalFound float64         `json:"totalFound"`
			Content    json.RawMessage `json:"content"`
		}
		if err := h.JSON(ctx, fmt.Sprintf("%s?limit=%d&offset=%d", base, srPage, len(list)), &page, fetch.Gap(srGap)); err != nil {
			return nil, false, pages, err
		}
		content, err := text.List[srPosting](page.Content, "SmartRecruiters postings")
		if err != nil {
			return nil, false, pages, err
		}
		list = append(list, content...)
		if len(content) == 0 || float64(len(list)) >= page.TotalFound {
			return list, true, pages, nil
		}
		for _, p := range content {
			delete(missing, string(p.ID))
		}
		if missing != nil && len(missing) == 0 {
			break
		}
	}
	return list, false, pages, nil
}

func srFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	base := srPostingsURL(company)
	list, complete, pages, err := srList(ctx, h, company, nil)
	if err != nil {
		return NewJobs{}, err
	}
	var found NewJobs
	var fresh []srPosting
	for _, p := range list {
		if known.Has(string(p.ID)) {
			found.Unchanged = append(found.Unchanged, string(p.ID))
		} else {
			fresh = append(fresh, p)
		}
	}
	take, more := DetailTurn(fresh, max(srDetailsPerCheck, srListShare*pages), maxDetails)
	for _, p := range take {
		var d srDetail
		if err := h.JSON(ctx, base+"/"+url.PathEscape(string(p.ID)), &d, fetch.Gap(srGap)); err != nil {
			if fail.Is404(err) {
				continue // closed between the list and now: skip it
			}
			return NewJobs{}, err
		}
		found.Jobs = append(found.Jobs, d.posting(company))
	}
	// Postings past the budget are new (never stored), so a complete list
	// still says which stored jobs closed; More has the crawler come back for them soon.
	found.Partial, found.More = !complete, more
	return found, nil
}

// UnmarshalJSON reads a detail and keeps its sections' order.
func (d *srDetail) UnmarshalJSON(b []byte) error {
	type plain srDetail
	if err := json.Unmarshal(b, (*plain)(d)); err != nil {
		return err
	}
	var raw struct {
		JobAd struct {
			Sections json.RawMessage `json:"sections"`
		} `json:"jobAd"`
	}
	if json.Unmarshal(b, &raw) == nil {
		d.JobAd.order = objectKeys(raw.JobAd.Sections)
	}
	return nil
}

// objectKeys are a JSON object's keys in the order written (nil for anything but an object).
func objectKeys(raw json.RawMessage) []string {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	var keys []string
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return keys
		}
		k, _ := t.(string)
		keys = append(keys, k)
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return keys
		}
	}
	return keys
}

func (d srDetail) posting(company string) job.Posting {
	l := d.Location
	p := job.Posting{
		Source:               job.SmartRecruiters,
		Company:              company,
		Identifier:           string(d.ID),
		Title:                strings.TrimSpace(d.Name),
		Description:          d.description(),
		URL:                  strings.TrimSpace(d.PostingURL),
		ApplyURL:             strings.TrimSpace(d.ApplyURL),
		DatePosted:           strings.TrimSpace(d.ReleasedDate),
		HiringOrganization:   job.Organization{Name: strings.TrimSpace(d.Company.Name)},
		EmploymentType:       rules.EmploymentTypeFromLabel(d.TypeOfEmployment.Label),
		OccupationalCategory: strings.TrimSpace(d.Department.Label),
		Industry:             strings.TrimSpace(d.Industry.Label),
		Seniority:            srSeniority[string(d.ExperienceLevel.ID)],
	}
	if p.URL == "" {
		p.URL = "https://jobs.smartrecruiters.com/" + company + "/" + string(d.ID)
	}
	// Remote jobs often come as { city: "Poland", region: "Remote" }: drop the "Remote" placeholder.
	place := job.Place{AddressLocality: srPlace(l.City), AddressRegion: srPlace(l.Region), AddressCountry: strings.ToUpper(strings.TrimSpace(l.Country))}
	if place != (job.Place{}) {
		p.JobLocation = []job.Place{place}
	}
	switch {
	case l.Remote:
		p.WorkplaceType = job.Remote
	case l.Hybrid:
		p.WorkplaceType = job.Hybrid
	}
	return p
}

// description is the job ad's sections as one text, each under its own "## " heading.
func (d srDetail) description() string {
	keys := slices.Clone(srSections)
	for _, k := range d.JobAd.order {
		if !slices.Contains(srSections, k) {
			keys = append(keys, k)
		}
	}
	var parts []string
	for _, k := range keys {
		s := d.JobAd.Sections[k]
		if s == nil {
			continue
		}
		body := text.HTMLToText(s.Text)
		if body == "" {
			continue
		}
		if title := strings.TrimSpace(s.Title); title != "" {
			body = "## " + title + "\n\n" + body
		}
		parts = append(parts, body)
	}
	return strings.Join(parts, "\n\n")
}

func srPlace(v string) string {
	s := strings.TrimSpace(v)
	if srRemoteTag.MatchString(s) {
		return ""
	}
	return s
}
