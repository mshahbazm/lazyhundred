package sources

// JazzHR: one XML feed with every open job and its body, then each job page
// for the schema.org JobPosting JSON-LD (dates, pay, remote) the feed lacks.
//
//	GET https://app.jazz.co/feeds/export/jobs/{slug}
//	GET https://{slug}.applytojob.com/apply/{code}/{title}
//
// The company id is the slug in {slug}.applytojob.com.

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

// app.jazz.co and every *.applytojob.com board are one shared JazzHR backend.
const jazzhrGap = 750 * time.Millisecond

var (
	jazzhrRoot     = regexp.MustCompile(`<jobs[\s/>]`)
	jazzhrJob      = regexp.MustCompile(`<job>([\s\S]*?)</job>`)
	jazzhrCDATA    = regexp.MustCompile(`<!\[CDATA\[([\s\S]*?)\]\]>`)
	jazzhrCode     = regexp.MustCompile(`/apply/([A-Za-z0-9]+)`)
	jazzhrLDScript = regexp.MustCompile(`(?i)<script[^>]*application/ld\+json[^>]*>([\s\S]*?)</script>`)
	jazzhrISO2     = regexp.MustCompile(`^[A-Z]{2}$`)
	jazzhrTags     = map[string]*regexp.Regexp{}
)

var jazzhrTypes = map[string]bool{"FULL_TIME": true, "PART_TIME": true, "CONTRACTOR": true, "TEMPORARY": true, "INTERN": true, "PER_DIEM": true, "VOLUNTEER": true, "OTHER": true}

func init() {
	for _, name := range []string{"company", "url", "title", "status", "description", "type", "city", "state", "country", "department"} {
		jazzhrTags[name] = regexp.MustCompile(`<` + name + `>([\s\S]*?)</` + name + `>`)
	}
}

var jazzhr = register(&Source{
	ID: job.JazzHR,
	// Job codes are JazzHR-wide, not per company.
	GlobalJobIDs: true,
	Gap:          jazzhrGap,
	// One request per job, each company a subdomain of one backend (applytojob.com): paced per
	// domain (fetch.PaceKey), a couple at once.
	PaceByDomain: true,
	MaxInFlight:  2,
	Validate:     text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		jobs, err := jazzhrFeed(ctx, h, company)
		if err != nil {
			return nil, err
		}
		for i, j := range jobs {
			page, err := h.Text(ctx, j.URL, fetch.Gap(jazzhrGap))
			if err != nil {
				if fail.Is404(err) {
					continue // closed since the feed was built: keep what the feed said
				}
				return nil, err
			}
			jobs[i] = jazzhrWithLD(j, page)
		}
		return jobs, nil
	},
	// The feed alone: the audit needs ids, not each job's page.
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, _ Known) ([]string, bool, error) {
		jobs, err := jazzhrFeed(ctx, h, company)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, len(jobs))
		for i, j := range jobs {
			ids[i] = j.Identifier
		}
		return ids, false, nil
	},
})

func jazzhrFeed(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
	xml, err := h.Text(ctx, "https://app.jazz.co/feeds/export/jobs/"+url.PathEscape(company), fetch.Gap(jazzhrGap))
	if err != nil {
		return nil, err
	}
	return parseJazzFeed(company, xml)
}

// jazzhrXMLText is the text of an XML node: CDATA kept as is, everything else entity-decoded, trimmed.
func jazzhrXMLText(raw string) string {
	var b strings.Builder
	last := 0
	for _, m := range jazzhrCDATA.FindAllStringSubmatchIndex(raw, -1) {
		b.WriteString(text.DecodeEntities(raw[last:m[0]]))
		b.WriteString(raw[m[2]:m[3]])
		last = m[1]
	}
	b.WriteString(text.DecodeEntities(raw[last:]))
	return strings.TrimSpace(b.String())
}

// jazzhrTag is the text of the first <name> element in xml ("" when there is none).
func jazzhrTag(xml, name string) string {
	m := jazzhrTags[name].FindStringSubmatch(xml)
	if m == nil {
		return ""
	}
	return jazzhrXMLText(m[1])
}

func parseJazzFeed(company, xml string) ([]job.Posting, error) {
	// An error page has no jobs either: only the feed itself can say "no jobs".
	if !jazzhrRoot.MatchString(xml) {
		return nil, fail.Shapef("JazzHR feed is not its job export (no <jobs>)")
	}
	head, _, _ := strings.Cut(xml, "<job>")
	name := jazzhrTag(head, "company")
	var out []job.Posting
	for _, m := range jazzhrJob.FindAllStringSubmatch(xml, -1) {
		j := m[1]
		u := jazzhrTag(j, "url")
		title := jazzhrTag(j, "title")
		// The board's own job code, as in the job's URL.
		code := ""
		if c := jazzhrCode.FindStringSubmatch(u); c != nil {
			code = c[1]
		}
		status := jazzhrTag(j, "status")
		if status == "" {
			status = "Open"
		}
		if u == "" || code == "" || title == "" || status != "Open" {
			continue
		}
		var places []job.Place
		if p := (job.Place{AddressLocality: jazzhrTag(j, "city"), AddressRegion: jazzhrTag(j, "state"), AddressCountry: jazzhrTag(j, "country")}); p != (job.Place{}) {
			places = append(places, p)
		}
		out = append(out, job.Posting{
			Source:               job.JazzHR,
			Company:              company,
			Identifier:           code,
			Title:                title,
			Description:          text.HTMLToText(jazzhrTag(j, "description")),
			URL:                  u,
			HiringOrganization:   job.Organization{Name: name},
			EmploymentType:       rules.EmploymentTypeFromLabel(jazzhrTag(j, "type")),
			JobLocation:          places,
			OccupationalCategory: jazzhrTag(j, "department"),
		})
	}
	return out, nil
}

// jazzhrWithLD adds what the job page's JobPosting JSON-LD (the last block
// typed so) says and the feed doesn't.
func jazzhrWithLD(j job.Posting, html string) job.Posting {
	var ld map[string]any
	for _, m := range jazzhrLDScript.FindAllStringSubmatch(html, -1) {
		var d map[string]any
		if json.Unmarshal([]byte(m[1]), &d) != nil {
			continue // not a JSON object: skip it
		}
		if t, _ := d["@type"].(string); t == "JobPosting" {
			ld = d
		}
	}
	if ld == nil {
		return j
	}
	var types []job.EmploymentType
	for _, t := range jazzhrAsList(ld["employmentType"]) {
		if s, _ := t.(string); jazzhrTypes[s] {
			types = append(types, job.EmploymentType(s))
		}
	}
	salary := breezyMap(ld["baseSalary"])
	v := breezyMap(salary["value"])
	unit, _ := v["unitText"].(string)
	minValue := text.Num(v["minValue"])
	if minValue == 0 {
		minValue = text.Num(v["value"])
	}
	// Only ISO codes: a country written out ("United States") isn't ours to map.
	var who []string
	for _, r := range jazzhrAsList(ld["applicantLocationRequirements"]) {
		if name, _ := breezyMap(r)["name"].(string); jazzhrISO2.MatchString(name) {
			who = append(who, name)
		}
	}
	org := breezyMap(ld["hiringOrganization"])
	j.DatePosted = text.Str(ld["datePosted"])
	j.ValidThrough = text.Str(ld["validThrough"])
	j.HiringOrganization.SameAs = text.Str(org["sameAs"])
	j.HiringOrganization.Logo = text.Str(org["logo"])
	if len(types) > 0 {
		j.EmploymentType = types
	}
	j.BaseSalary = (&job.Salary{Currency: text.Str(salary["currency"]), MinValue: minValue, MaxValue: text.Num(v["maxValue"]), UnitText: rules.UnitOf(unit)}).Clean()
	j.ApplicantLocationRequirements = who
	j.WorkplaceType = ""
	if t, _ := ld["jobLocationType"].(string); t == "TELECOMMUTE" {
		j.WorkplaceType = job.Remote
	}
	return j
}

// jazzhrAsList is a JSON-LD value that may be one item or a list of them, as a list.
func jazzhrAsList(v any) []any {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		return t
	}
	return []any{v}
}
