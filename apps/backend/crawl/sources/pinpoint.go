package sources

// Pinpoint: one request lists every open posting with its full text; the
// posting's own page adds what the list leaves out (date posted, country, the
// employer's name and website), from its schema.org JSON-LD. A scheduled check
// reads that page only for postings we don't have yet (FetchNew).
//
//	GET https://{slug}.pinpointhq.com/postings.json
//	GET https://{slug}.pinpointhq.com/en/postings/{uuid}   (HTML with a JobPosting JSON-LD)
//
// The company id is the subdomain in {slug}.pinpointhq.com. Each board has its
// own robots.txt: a live one allows both paths, a closed one disallows
// everything, so it is read first and a board it closes to us fails its check
// (never "no jobs", which would close every stored one).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/ld"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	// Every board is a subdomain of pinpointhq.com on one backend.
	pinpointGap = time.Second
	// Every board shares that backend and its one gap (paced per domain): more at once only queue on it.
	pinpointMaxInFlight = 2
	// One page request per new posting: a check reads at most this many and
	// leaves the rest (new, never stored) for the next check.
	pinpointMaxDetails = 200
)

var pinpointLabel = regexp.MustCompile(`(?i)^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

var pinpoint = register(&Source{
	ID:          job.Pinpoint,
	Gap:         pinpointGap,
	MaxInFlight: pinpointMaxInFlight,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey).
	PaceByDomain: true,
	Validate: func(company string) error {
		if !pinpointLabel.MatchString(company) {
			return fmt.Errorf("invalid Pinpoint subdomain: %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		got, err := pinpointFetchNew(ctx, h, company, IDs{}, 0)
		return got.Jobs, err
	},
	FetchNew: pinpointFetchNew,
})

// pinpointPosting is one posting in postings.json.
type pinpointPosting struct {
	ID                             json.RawMessage `json:"id"` // a number or a string
	Title                          string          `json:"title"`
	URL                            string          `json:"url"`
	Description                    string          `json:"description"`
	KeyResponsibilities            string          `json:"key_responsibilities"`
	KeyResponsibilitiesHeader      string          `json:"key_responsibilities_header"`
	SkillsKnowledgeExpertise       string          `json:"skills_knowledge_expertise"`
	SkillsKnowledgeExpertiseHeader string          `json:"skills_knowledge_expertise_header"`
	Benefits                       string          `json:"benefits"`
	BenefitsHeader                 string          `json:"benefits_header"`
	CompensationVisible            bool            `json:"compensation_visible"`
	CompensationMinimum            any             `json:"compensation_minimum"` // a number or a numeric string
	CompensationMaximum            any             `json:"compensation_maximum"`
	CompensationCurrency           string          `json:"compensation_currency"`
	CompensationFrequency          string          `json:"compensation_frequency"`
	DeadlineAt                     string          `json:"deadline_at"`
	EmploymentType                 string          `json:"employment_type"`
	EmploymentTypeText             *string         `json:"employment_type_text"`
	WorkplaceType                  string          `json:"workplace_type"`
	Job                            *struct {
		Department *struct {
			Name string `json:"name"`
		} `json:"department"`
	} `json:"job"`
	Location *struct {
		Name     string `json:"name"`
		City     string `json:"city"`
		Province string `json:"province"`
	} `json:"location"`
}

type pinpointFresh struct {
	p   pinpointPosting
	id  string
	url string
}

func pinpointFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	origin := "https://" + strings.ToLower(company) + ".pinpointhq.com"
	robots, err := h.FetchRobots(ctx, origin)
	if err != nil {
		return NewJobs{}, err
	}
	if !robots("/postings.json") {
		return NewJobs{}, fail.Shapef("Pinpoint board closed to crawlers (robots.txt disallows /postings.json): %s", origin)
	}
	var answer struct {
		Data json.RawMessage `json:"data"`
	}
	if err := h.JSON(ctx, origin+"/postings.json", &answer, fetch.Gap(pinpointGap)); err != nil {
		return NewJobs{}, err
	}
	listed, err := text.List[pinpointPosting](answer.Data, "Pinpoint postings")
	if err != nil {
		return NewJobs{}, err
	}
	var unchanged []string
	var fresh []pinpointFresh
	for _, p := range listed {
		id := jsonIDText(p.ID)
		if known.Has(id) {
			unchanged = append(unchanged, id)
			continue
		}
		// Only the board's own posting pages (the list names them; never another host).
		u := strings.TrimSpace(p.URL)
		if u == "" || !strings.HasPrefix(u, origin+"/") {
			continue
		}
		parsed, err := url.Parse(u)
		if err != nil || !robots(parsed.EscapedPath()) {
			continue
		}
		fresh = append(fresh, pinpointFresh{p, id, u})
	}
	take, more := DetailTurn(fresh, pinpointMaxDetails, maxDetails)
	var jobs []job.Posting
	for _, f := range take {
		page, err := h.Text(ctx, f.url, fetch.Gap(pinpointGap))
		if err != nil {
			if fail.Is404(err) {
				continue // closed between the list and now
			}
			return NewJobs{}, err
		}
		var fromPage *job.Posting
		if found := ld.JobPostings(page); len(found) > 0 {
			if p, ok := ld.FromJobPosting(found[0], ld.Identity{Source: job.Pinpoint, Company: company, Identifier: f.id, URL: f.url}); ok {
				fromPage = &p
			}
		}
		if p, ok := mapPinpoint(company, f.p, fromPage); ok {
			jobs = append(jobs, p)
		}
	}
	// The list is whole; postings left past pinpointMaxDetails are new (never
	// stored), so none counts as missing wrongly, and More has the crawler come
	// back for them soon.
	return NewJobs{Jobs: jobs, Unchanged: unchanged, More: more}, nil
}

// jsonIDText is the posting's id as text, whether the list writes it as a number or a string.
func jsonIDText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return strings.TrimSpace(string(raw))
}

var pinpointWorkplace = map[string]job.WorkplaceType{"remote": job.Remote, "hybrid": job.Hybrid, "onsite": job.Onsite}

// mapPinpoint is a posting from the list, with what its page's JSON-LD adds (fromPage, nil when the page had none).
func mapPinpoint(company string, p pinpointPosting, fromPage *job.Posting) (job.Posting, bool) {
	title := strings.TrimSpace(p.Title)
	u := strings.TrimSpace(p.URL)
	if title == "" || u == "" {
		return job.Posting{}, false
	}
	var parts []string
	for _, s := range []string{
		text.HTMLToText(p.Description),
		pinpointSection(p.KeyResponsibilitiesHeader, p.KeyResponsibilities),
		pinpointSection(p.SkillsKnowledgeExpertiseHeader, p.SkillsKnowledgeExpertise),
		pinpointSection(p.BenefitsHeader, p.Benefits),
	} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	// "permanent", "full_time", "fixed_term_contract", "apprentice"… (the page's own employmentType is mostly OTHER).
	label := p.EmploymentType
	if p.EmploymentTypeText != nil {
		label = *p.EmploymentTypeText
	}
	out := job.Posting{
		Source:         job.Pinpoint,
		Company:        company,
		Identifier:     jsonIDText(p.ID),
		Title:          title,
		Description:    strings.Join(parts, "\n\n"),
		URL:            u,
		ValidThrough:   strings.TrimSpace(p.DeadlineAt),
		EmploymentType: rules.EmploymentTypeFromLabel(label),
		JobLocation:    []job.Place{},
		WorkplaceType:  pinpointWorkplace[strings.ToLower(strings.TrimSpace(p.WorkplaceType))],
	}
	if fromPage != nil {
		out.DatePosted = fromPage.DatePosted
		out.HiringOrganization = fromPage.HiringOrganization
		out.JobLocation = append(out.JobLocation, fromPage.JobLocation...)
	}
	if p.CompensationVisible {
		out.BaseSalary = pinpointSalary(p)
	}
	// Without the page's address, the list's own (free text, no country).
	if len(out.JobLocation) == 0 && p.Location != nil {
		locality := strings.TrimSpace(p.Location.City)
		if locality == "" {
			locality = strings.TrimSpace(p.Location.Name)
		}
		if pl := (job.Place{AddressLocality: locality, AddressRegion: strings.TrimSpace(p.Location.Province)}); pl != (job.Place{}) {
			out.JobLocation = append(out.JobLocation, pl)
		}
	}
	if p.Job != nil && p.Job.Department != nil {
		out.OccupationalCategory = strings.TrimSpace(p.Job.Department.Name)
	}
	return out, true
}

// pinpointSection is one of the posting's titled parts, its title as a "## " heading.
func pinpointSection(header, html string) string {
	body := text.HTMLToText(html)
	if body == "" {
		return ""
	}
	if h := strings.TrimSpace(header); h != "" {
		return "## " + h + "\n\n" + body
	}
	return body
}

// pinpointSalary is the posting's pay as written (normalize cleans it).
func pinpointSalary(p pinpointPosting) *job.Salary {
	s := &job.Salary{
		Currency: strings.TrimSpace(p.CompensationCurrency),
		MinValue: text.Num(p.CompensationMinimum),
		MaxValue: text.Num(p.CompensationMaximum),
		UnitText: rules.UnitOf(p.CompensationFrequency),
	}
	return s.Clean()
}
