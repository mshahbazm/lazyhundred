package sources

// Greenhouse: one request returns every open job with its full description.
//
//	GET https://boards-api.greenhouse.io/v1/boards/{slug}/jobs?content=true&pay_transparency=true
//
// The company id is the board slug in job-boards.greenhouse.io/{slug}.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/site"
	"app/crawl/text"
)

// boards-api.greenhouse.io is shared by every Greenhouse customer, but it is a cached public API.
const greenhouseGap = 500 * time.Millisecond

var _ = register(&Source{
	ID:           job.Greenhouse,
	GlobalJobIDs: true,
	Gap:          greenhouseGap,
	// One API host for every company: a few at once keep it busy.
	MaxInFlight: 8,
	// One request for the list, and the API answers If-None-Match with 304.
	OneRequest: true,
	Validate:   text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		var data struct {
			Jobs json.RawMessage `json:"jobs"`
		}
		u := "https://boards-api.greenhouse.io/v1/boards/" + url.PathEscape(company) + "/jobs?content=true&pay_transparency=true"
		if err := h.JSON(ctx, u, &data, fetch.Gap(greenhouseGap)); err != nil {
			return nil, err
		}
		list, err := text.List[greenhouseJob](data.Jobs, "Greenhouse jobs")
		if err != nil {
			return nil, err
		}
		out := make([]job.Posting, len(list))
		for i, j := range list {
			out[i] = j.posting(company)
		}
		return out, nil
	},
	// A hosted board shows the company's logo, linked to its site when the
	// company set one. (A board behind the company's own careers page needs no
	// request for the site: its jobs' URLs are on it.)
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite, GivesLogo},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			html, err := h.Text(ctx, "https://job-boards.greenhouse.io/"+url.PathEscape(company), fetch.Gap(site.PageGap))
			if err != nil {
				return AtsProfile{}, err
			}
			var p AtsProfile
			for _, a := range site.CompanyLinks(html) {
				if greenhouseLogoClass.MatchString(a.Attrs) {
					p.Website = a.Href
					break
				}
			}
			if m := greenhouseLogoImg.FindStringSubmatch(html); m != nil {
				p.Logo = m[1]
			}
			return p, nil
		},
	},
})

var (
	greenhouseLogoClass = regexp.MustCompile(`\bclass\s*=\s*["']logo["']`)
	greenhouseLogoImg   = regexp.MustCompile(`(?i)<img\b[^>]*\bsrc\s*=\s*["'](https:[^"']+)["'][^>]*\bclass\s*=\s*["']logo["']`)
)

type greenhousePay struct {
	MinCents     any    `json:"min_cents"`
	MaxCents     any    `json:"max_cents"`
	CurrencyType string `json:"currency_type"`
	Title        string `json:"title"`
}

type greenhouseJob struct {
	ID    numberOrText `json:"id"`
	Title string       `json:"title"`
	// HTML, itself entity-escaped.
	Content     string `json:"content"`
	AbsoluteURL string `json:"absolute_url"`
	CompanyName string `json:"company_name"`
	Location    struct {
		Name string `json:"name"`
	} `json:"location"`
	Departments []struct {
		Name string `json:"name"`
	} `json:"departments"`
	FirstPublished string          `json:"first_published"`
	UpdatedAt      string          `json:"updated_at"`
	PayInputRanges []greenhousePay `json:"pay_input_ranges"`
	// The employer's custom fields, some naming the workplace ("Workplace Type": "Hybrid").
	Metadata []struct {
		Name  string `json:"name"`
		Value any    `json:"value"`
	} `json:"metadata"`
}

var bareRemote = regexp.MustCompile(`(?i)^\s*remote\s*$`)

func (j greenhouseJob) posting(company string) job.Posting {
	p := job.Posting{
		Source:             job.Greenhouse,
		Company:            company,
		Identifier:         string(j.ID),
		Title:              strings.TrimSpace(j.Title),
		Description:        text.HTMLToText(text.DecodeEntities(j.Content)),
		URL:                j.AbsoluteURL,
		DatePosted:         firstOf(strings.TrimSpace(j.FirstPublished), strings.TrimSpace(j.UpdatedAt)),
		HiringOrganization: job.Organization{Name: strings.TrimSpace(j.CompanyName)},
	}
	if len(j.PayInputRanges) > 0 {
		p.BaseSalary = greenhouseSalary(j.PayInputRanges[0])
	}
	// "Remote, Canada; Remote, United States": one place per ";" part. A bare "Remote" is no place.
	for _, l := range strings.Split(j.Location.Name, ";") {
		if strings.TrimSpace(l) != "" && !bareRemote.MatchString(l) {
			p.JobLocation = append(p.JobLocation, greenhousePlace(strings.TrimSpace(l)))
		}
	}
	if len(j.Departments) > 0 {
		p.OccupationalCategory = strings.TrimSpace(j.Departments[0].Name)
	}
	// The employer's own field first; else the location label when it says the same for every place.
	for _, m := range j.Metadata {
		if v, ok := m.Value.(string); ok && greenhouseWorkplaceField.MatchString(m.Name) {
			p.WorkplaceType = greenhouseWorkplace(v)
			break
		}
	}
	if p.WorkplaceType == "" {
		p.WorkplaceType = greenhouseLocationWorkplace(j.Location.Name)
	}
	return p
}

// greenhouseSalary: the pay period is only ever in the range's title ("India
// Annual Pay Range"); often there is none ("Salary Range"), and CleanSalary
// reads a yearly-sized one as yearly.
func greenhouseSalary(r greenhousePay) *job.Salary {
	lo, hi := text.Num(r.MinCents), text.Num(r.MaxCents)
	if lo == 0 && hi == 0 {
		return nil
	}
	return &job.Salary{Currency: strings.TrimSpace(r.CurrencyType), MinValue: lo / 100, MaxValue: hi / 100, UnitText: rules.UnitOf(r.Title)}
}

var (
	usaOrUAE     = regexp.MustCompile(`(?i)^(usa|uae)$`)
	remoteOnly   = regexp.MustCompile(`(?i)^remote$`)
	notRemoteRe  = regexp.MustCompile(`\b(not|non|no)[- ]remote`)
	hybridFlex   = regexp.MustCompile(`hybrid|\bflex`)
	remoteWords  = regexp.MustCompile(`remote|virtual|work from home`)
	onsiteWords  = regexp.MustCompile(`on-?site|in[- ]office|^office$`)
	remoteWordRe = regexp.MustCompile(`(?i)\bremote\b`)
	notRemoteOrH = regexp.MustCompile(`(?i)\bhybrid\b|\b(not|non|no)[- ]remote\b`)
	hybridWordRe = regexp.MustCompile(`(?i)\bhybrid\b`)

	greenhouseWorkplaceField = regexp.MustCompile(`(?i)workplace|remote|work (type|arrangement|model|location|setting)|location type|on-?site`)
)

// greenhousePlace: "Paris, France" → locality + country code; "San Francisco, CA" stays free text.
func greenhousePlace(name string) job.Place {
	parts := strings.Split(name, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	last := parts[len(parts)-1]
	// Only a full name counts here: in free text "CA" is California, not Canada.
	country := ""
	if utf16Len(last) > 3 || usaOrUAE.MatchString(last) {
		country = text.CountryCode(last)
	}
	if country == "" {
		return job.Place{AddressLocality: name}
	}
	rest := strings.Join(parts[:len(parts)-1], ", ")
	if remoteOnly.MatchString(rest) {
		rest = ""
	}
	return job.Place{AddressLocality: strings.TrimSpace(rest), AddressCountry: country}
}

// greenhouseWorkplace reads the employer's own workplace custom field
// ("Workplace Type", "Remote Status", "Work Arrangement", "Location Type":
// Remote / Hybrid / Onsite) plainly; a label we can't place says nothing (the
// text rules decide).
func greenhouseWorkplace(label string) job.WorkplaceType {
	l := strings.ToLower(label)
	switch {
	case notRemoteRe.MatchString(l):
		return job.Onsite
	case hybridFlex.MatchString(l):
		return job.Hybrid
	case remoteWords.MatchString(l):
		return job.Remote
	case onsiteWords.MatchString(l):
		return job.Onsite
	}
	return ""
}

// greenhouseLocationWorkplace is the location label when every place in it
// says the same workplace: "Remote", "Remote, Canada; Remote, United States",
// "Hybrid - London". The places drop the word (a bare "Remote" is no place),
// so this is where it is read.
func greenhouseLocationWorkplace(name string) job.WorkplaceType {
	var parts []string
	for _, p := range strings.Split(name, ";") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	all := func(ok func(string) bool) bool {
		for _, p := range parts {
			if !ok(p) {
				return false
			}
		}
		return true
	}
	if all(func(p string) bool { return remoteWordRe.MatchString(p) && !notRemoteOrH.MatchString(p) }) {
		return job.Remote
	}
	if all(hybridWordRe.MatchString) {
		return job.Hybrid
	}
	return ""
}

// ── small helpers the readers in this package share ─────────────────────────

// numberOrText is a job id a site sends as a JSON number (Greenhouse, Recruitee,
// Personio's search.json) or a string, kept as its text: a float would round a
// long id and print it in exponent form.
type numberOrText string

func (n *numberOrText) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) {
		*n = ""
		return nil
	}
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*n = numberOrText(s)
		return nil
	}
	var num json.Number
	if err := json.Unmarshal(b, &num); err != nil {
		return err
	}
	*n = numberOrText(num.String())
	return nil
}

// firstOf is the first non-empty value.
func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// utf16Len is a string's length as JavaScript counts it, where the TypeScript readers compared lengths.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// isoMillis is a time as JavaScript's Date.toISOString writes it (UTC, milliseconds), the stored form of these dates.
func isoMillis(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// jsNumber writes a number as JavaScript prints it in text ("40", "37.5").
func jsNumber(n float64) string {
	return strconv.FormatFloat(n, 'f', -1, 64)
}
