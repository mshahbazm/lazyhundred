package sources

// Zoho Recruit: the careers page lists jobs as JSON in a hidden <input id="jobs">;
// each job page embeds the full record (HTML body, pay, date) as `var jobs = JSON.parse('…')`.
//
//	GET https://{host}/jobs/Careers   then   GET https://{host}/jobs/Careers/{id}
//
// The company id is the slug for zohorecruit.com, or the full host for another
// region: "acme" or "acme.zohorecruit.eu" / ".in" / ".com.au" / ".jp".
//
// Records are read loosely (map[string]any): every company configures its own
// fields, and some fill a required one with "." or "-".

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

// Each company is its own subdomain, but the pages are ~1.7 MB each from one shared Zoho service.
const zohoGap = time.Second

var (
	zohoHostRe     = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9-]{0,62}\.zohorecruit\.(com|eu|in|com\.au|jp)$`)
	zohoJobsInput  = regexp.MustCompile(`<input\b[^>]*\bid="jobs"[^>]*>`)
	zohoValue      = regexp.MustCompile(`\bvalue="([^"]*)"`)
	zohoMissing    = regexp.MustCompile(`(?i)<title>\s*Page does not exist`)
	zohoDetail     = regexp.MustCompile(`var jobs = JSON\.parse\('((?:[^'\\]|\\.)*)'\)`)
	zohoWordy      = regexp.MustCompile(`[\p{L}\p{N}]`)
	zohoISODate    = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
	zohoJSEscapeRe = regexp.MustCompile(`\\(x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|[\s\S])`)
)

var zohorecruit = register(&Source{
	ID: job.ZohoRecruit,
	// Job ids are Zoho-wide record ids, not per company.
	GlobalJobIDs: true,
	Gap:          zohoGap,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey), a couple at once.
	PaceByDomain: true,
	MaxInFlight:  2,
	Validate: func(company string) error {
		if !strings.Contains(company, ".") {
			return text.CheckSlug(company)
		}
		if !zohoHostRe.MatchString(company) {
			return fmt.Errorf("invalid zoho recruit host: %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		base := zohoCareers(company)
		listed, err := zohoList(ctx, h, company)
		if err != nil {
			return nil, err
		}
		var jobs []job.Posting
		for _, j := range listed {
			id := zohoID(j["id"])
			page, err := h.Text(ctx, base+"/"+url.PathEscape(id), fetch.Gap(zohoGap))
			if err != nil {
				if fail.Is404(err) {
					continue // closed since the list was built
				}
				return nil, err
			}
			full, err := parseZohoDetail(page)
			if err != nil {
				return nil, err
			}
			// The page's record wins, field by field, over the list's.
			for k, v := range full {
				j[k] = v
			}
			jobs = append(jobs, mapZoho(company, j))
		}
		return jobs, nil
	},
	// The careers page alone: the audit needs ids, not each job's page.
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, _ Known) ([]string, bool, error) {
		listed, err := zohoList(ctx, h, company)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, len(listed))
		for i, j := range listed {
			ids[i] = zohoID(j["id"])
		}
		return ids, false, nil
	},
})

func zohoHost(company string) string {
	if strings.Contains(company, ".") {
		return company
	}
	return company + ".zohorecruit.com"
}

func zohoCareers(company string) string { return "https://" + zohoHost(company) + "/jobs/Careers" }

// zohoList is the careers page's job list; fail.NotFound for a company Zoho doesn't know.
func zohoList(ctx context.Context, h *fetch.Client, company string) ([]map[string]any, error) {
	base := zohoCareers(company)
	html, err := h.Text(ctx, base, fetch.Gap(zohoGap))
	if err != nil {
		return nil, err
	}
	listed, ok, err := parseZohoList(html)
	if err != nil || ok {
		return listed, err
	}
	// A closed or unknown company answers 200 with Zoho's "Page does not exist" page.
	if zohoMissing.MatchString(html) {
		return nil, &fail.NotFound{URL: base}
	}
	return nil, fail.Shapef("Zoho careers page without its job list: %s", base)
}

// parseZohoList is the published jobs from the careers page; ok is false when the page has no job list.
func parseZohoList(html string) (jobs []map[string]any, ok bool, err error) {
	input := zohoJobsInput.FindString(html)
	if input == "" {
		return nil, false, nil
	}
	m := zohoValue.FindStringSubmatch(input)
	if m == nil {
		return nil, false, nil
	}
	if m[1] == "" {
		return nil, true, nil
	}
	all, err := text.List[map[string]any](json.RawMessage(text.DecodeEntities(m[1])), "Zoho careers job list")
	if err != nil {
		return nil, false, err
	}
	for _, j := range all {
		if published, said := j["Publish"].(bool); (said && !published) || !zohoTruthy(j["id"]) {
			continue
		}
		jobs = append(jobs, j)
	}
	return jobs, true, nil
}

// parseZohoDetail is the job page's own record, from its `var jobs = JSON.parse('…')`
// (a JS string literal); nil when the page has none.
func parseZohoDetail(html string) (map[string]any, error) {
	m := zohoDetail.FindStringSubmatch(html)
	if m == nil {
		return nil, nil
	}
	records, err := text.List[map[string]any](json.RawMessage(zohoUnescapeJS(m[1])), "Zoho job record")
	if err != nil || len(records) == 0 {
		return nil, err
	}
	return records[0], nil
}

// zohoUnescapeJS reads a single-quoted JS string literal's body: \xHH and \uHHHH
// (surrogate pairs joined), \n and \t, \r dropped, any other escaped character as itself.
func zohoUnescapeJS(s string) string {
	var b strings.Builder
	pendingHigh := rune(-1)
	flush := func() {
		if pendingHigh >= 0 {
			b.WriteRune(pendingHigh) // a lone surrogate: written as U+FFFD, as Go strings must be valid
			pendingHigh = -1
		}
	}
	last := 0
	for _, m := range zohoJSEscapeRe.FindAllStringSubmatchIndex(s, -1) {
		if m[0] > last {
			flush()
			b.WriteString(s[last:m[0]])
		}
		last = m[1]
		e := s[m[2]:m[3]]
		if len(e) > 1 && (e[0] == 'x' || e[0] == 'u') {
			code, _ := strconv.ParseUint(e[1:], 16, 32)
			r := rune(code)
			switch {
			case utf16.IsSurrogate(r) && r < 0xDC00:
				flush()
				pendingHigh = r
			case utf16.IsSurrogate(r) && pendingHigh >= 0:
				b.WriteRune(utf16.DecodeRune(pendingHigh, r))
				pendingHigh = -1
			default:
				flush()
				b.WriteRune(r)
			}
			continue
		}
		flush()
		switch e {
		case "n":
			b.WriteByte('\n')
		case "t":
			b.WriteByte('\t')
		case "r":
		default:
			b.WriteString(e)
		}
	}
	flush()
	b.WriteString(s[last:])
	return b.String()
}

// zohoID is a record id as text (Zoho writes them as strings; a number is read too).
func zohoID(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

// zohoTruthy is JavaScript's truthiness, for flags a company may store as text.
func zohoTruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0
	}
	return true
}

// zohoWords is a field's text, or "" when a company filled a required field with "." or "-".
func zohoWords(v any) string {
	s, _ := v.(string)
	if !zohoWordy.MatchString(s) {
		return ""
	}
	return strings.TrimSpace(s)
}

func mapZoho(company string, j map[string]any) job.Posting {
	id := zohoID(j["id"])
	var places []job.Place
	if p := (job.Place{AddressLocality: zohoWords(j["City"]), AddressRegion: zohoWords(j["State"]), AddressCountry: zohoWords(j["Country"])}); p != (job.Place{}) {
		places = append(places, p)
	}
	label, _ := j["Job_Type"].(string)
	out := job.Posting{
		Source:               job.ZohoRecruit,
		Company:              company,
		Identifier:           id,
		Title:                workdayStr(text.Str(j["Posting_Title"]), text.Str(j["Job_Opening_Name"])),
		Description:          text.HTMLToText(zohoString(j["Job_Description"])),
		URL:                  "https://" + zohoHost(company) + "/jobs/Careers/" + id,
		EmploymentType:       rules.EmploymentTypeFromLabel(label),
		JobLocation:          places,
		OccupationalCategory: text.Str(breezyMap(j["Department_Name"])["name"]),
		Industry:             text.Str(j["Industry"]),
	}
	// Only an ISO date: some companies' locales write dates other ways.
	if d := zohoString(j["Date_Opened"]); zohoISODate.MatchString(d) {
		out.DatePosted = d
	}
	// The ATS's own pay field, but free text: read with the description rules.
	if pay := zohoString(j["Salary"]); pay != "" {
		out.BaseSalary = rules.SalaryFrom(pay, []string{zohoWords(j["Country"])})
	}
	// `false` only means "not marked remote": leave it to the text.
	if zohoTruthy(j["Remote_Job"]) {
		out.WorkplaceType = job.Remote
	}
	return out
}

func zohoString(v any) string {
	s, _ := v.(string)
	return s
}
