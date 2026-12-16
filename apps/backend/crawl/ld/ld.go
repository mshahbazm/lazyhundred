// Package ld reads what Google for Jobs reads: the schema.org JobPosting
// JSON-LD in a job page, mapped onto job.Posting (whose names already follow
// it), and the sitemaps job sites list their jobs in.
package ld

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"app/crawl/fail"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/site"
	"app/crawl/text"
)

// JobPosting is a schema.org JobPosting as pages embed it: loosely typed, every field may be missing or oddly shaped.
type JobPosting map[string]any

// Nesting a JobPosting can sit in (@graph inside an array inside …); deeper is junk.
const maxDepth = 4

var ldScript = regexp.MustCompile(`(?is)<script\b[^>]*type=["']?application/ld\+json["']?[^>]*>(.*?)</script>`)

// JobPostings are every schema.org JobPosting in a page's JSON-LD blocks (top level, in arrays, or in an @graph).
func JobPostings(html string) []JobPosting {
	var out []JobPosting
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		if depth > maxDepth || v == nil {
			return
		}
		switch t := v.(type) {
		case []any:
			for _, x := range t {
				walk(x, depth+1)
			}
		case map[string]any:
			if typed(t["@type"], "JobPosting") {
				out = append(out, JobPosting(t))
			} else if g, ok := t["@graph"]; ok && g != nil {
				walk(g, depth+1)
			}
		}
	}
	for _, m := range ldScript.FindAllStringSubmatch(html, -1) {
		var v any
		if json.Unmarshal([]byte(m[1]), &v) == nil {
			walk(v, 0)
		}
		// not JSON: skip that block
	}
	return out
}

func typed(v any, name string) bool {
	for _, t := range list(v) {
		if s, ok := t.(string); ok && s == name {
			return true
		}
	}
	return false
}

// Identity is who and where a job is, from outside the JSON-LD (the site's URL and its own id).
type Identity struct {
	Source     job.ATS
	Company    string
	Identifier string
	URL        string
}

var telecommute = regexp.MustCompile(`(?i)telecommute`)

// FromJobPosting maps a JSON-LD JobPosting onto ours; ok is false without a
// title. Only what the markup states: a value we can't read is left out, for
// the text rules to fill.
func FromJobPosting(p JobPosting, id Identity) (job.Posting, bool) {
	title := textOf(p["title"])
	if title == "" {
		return job.Posting{}, false
	}
	org := obj(p["hiringOrganization"])
	var places []job.Place
	allRemote := true
	saidAny := false
	for _, v := range list(p["jobLocation"]) {
		pl, said := place(v)
		if !said {
			allRemote = false
			continue
		}
		saidAny = true
		if pl == (job.Place{}) {
			continue // a place that only said "remote"
		}
		allRemote = false
		places = append(places, pl)
	}
	// Some sites write "Remote" where the place goes (iCIMS: addressCountry "Remote"): that says remote, not where.
	remote := saidAny && allRemote
	for _, t := range list(p["jobLocationType"]) {
		if s, ok := t.(string); ok && telecommute.MatchString(s) {
			remote = true
		}
	}
	out := job.Posting{
		Source:       id.Source,
		Company:      id.Company,
		Identifier:   id.Identifier,
		URL:          id.URL,
		Title:        title,
		Description:  text.HTMLToText(html(p["description"])),
		DatePosted:   text.Str(p["datePosted"]),
		ValidThrough: text.Str(p["validThrough"]),
		HiringOrganization: job.Organization{
			Name:   textOf(org["name"]),
			SameAs: website([]any{org["sameAs"], org["url"]}),
			Logo:   urlOf(org["logo"]),
		},
		EmploymentType:                employmentTypes(p["employmentType"]),
		BaseSalary:                    Salary(p["baseSalary"]),
		JobLocation:                   places,
		ApplicantLocationRequirements: applicantCountries(p["applicantLocationRequirements"]),
		OccupationalCategory:          textOf(p["occupationalCategory"]),
		Industry:                      textOf(p["industry"]),
		WorkHours:                     textOf(p["workHours"]),
	}
	if remote {
		out.WorkplaceType = job.Remote
	}
	return out, true
}

// ── field readers ───────────────────────────────────────────────────────────

func obj(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

// list is v as a list: nothing for null, itself when a list, else one item (JavaScript's [v].flat()).
func list(v any) []any {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		return t
	}
	return []any{v}
}

// Sites fill blanks with a placeholder instead of leaving them out (iCIMS: "UNAVAILABLE").
var placeholder = regexp.MustCompile(`(?i)^(unavailable|n/?a|none|null|undefined|-+)$`)

// textOf is a short text value: entities decoded, placeholders dropped.
func textOf(v any) string {
	if n, ok := v.(float64); ok {
		v = strconv.FormatFloat(n, 'f', -1, 64)
	}
	s := text.Str(v)
	if s == "" {
		return ""
	}
	t := strings.TrimSpace(text.DecodeEntities(s))
	if placeholder.MatchString(t) {
		return ""
	}
	return t
}

var (
	tagOpen     = regexp.MustCompile(`(?i)<[a-z]`)
	encodedOpen = regexp.MustCompile(`(?i)&lt;[a-z]`)
	httpURL     = regexp.MustCompile(`(?i)^https?://`)
	bareHost    = regexp.MustCompile(`(?i)^[a-z0-9-]+(\.[a-z0-9-]+)+(/.*)?$`)
)

// html is the description's HTML. Some pages entity-encode it once more (&lt;p&gt;): decode that so the tags read as tags.
func html(v any) string {
	s := text.Str(v)
	if s != "" && !tagOpen.MatchString(s) && encodedOpen.MatchString(s) {
		return text.DecodeEntities(s)
	}
	return s
}

func urlOf(v any) string {
	if m, ok := v.(map[string]any); ok {
		v = m["url"]
	} else if _, isList := v.([]any); isList {
		v = nil // JavaScript reads a list's url as undefined
	}
	s := textOf(v)
	if !httpURL.MatchString(s) {
		return ""
	}
	return s
}

// website is the employer's website: the first of the candidates (each sameAs
// entry, then the organization's url) that names one (site.WebsiteFrom).
// Pages often leave the scheme off ("www.sas.com").
func website(candidates []any) string {
	var flat []any
	for _, c := range candidates {
		for _, x := range list(c) {
			flat = append(flat, list(x)...)
		}
	}
	for _, v := range flat {
		s := textOf(v)
		if s == "" || strings.ContainsAny(s, " \t\n\r") {
			continue
		}
		href := ""
		if httpURL.MatchString(s) {
			href = s
		} else if bareHost.MatchString(s) {
			href = "https://" + s
		}
		if href != "" && site.WebsiteFrom(href) != "" {
			return href
		}
	}
	return ""
}

var (
	schemaTypes = map[string]bool{"FULL_TIME": true, "PART_TIME": true, "CONTRACTOR": true, "TEMPORARY": true, "INTERN": true, "PER_DIEM": true, "VOLUNTEER": true}
	typeSep     = regexp.MustCompile(`[\s-]+`)
)

// employmentTypes keeps schema.org values only. OTHER says nothing (iCIMS puts it on every job), so it is left to the text.
func employmentTypes(v any) []job.EmploymentType {
	var out []job.EmploymentType
	seen := map[string]bool{}
	for _, t := range list(v) {
		s, _ := t.(string)
		s = typeSep.ReplaceAllString(strings.ToUpper(strings.TrimSpace(s)), "_")
		if schemaTypes[s] && !seen[s] {
			seen[s] = true
			out = append(out, job.EmploymentType(s))
		}
	}
	return out
}

// Salary reads baseSalary: a MonetaryAmount whose value is a number or a QuantitativeValue.
func Salary(v any) *job.Salary {
	items := list(v)
	if len(items) == 0 {
		return nil
	}
	s := obj(items[0])
	if s == nil {
		return nil
	}
	q := obj(s["value"])
	first := func(vs ...any) float64 {
		for _, x := range vs {
			if n := text.Num(x); n > 0 {
				return n
			}
		}
		return 0
	}
	lo := first(q["minValue"], q["value"], s["value"], s["minValue"])
	hi := first(q["maxValue"], s["maxValue"])
	if lo == 0 && hi == 0 {
		return nil
	}
	unit := q["unitText"]
	if unit == nil {
		unit = s["unitText"]
	}
	return &job.Salary{Currency: textOf(s["currency"]), MinValue: lo, MaxValue: hi, UnitText: rules.UnitOf(textOf(unit))}
}

var remoteWord = regexp.MustCompile(`(?i)^(remote|anywhere|virtual|telecommute)$`)

func notRemote(s string) string {
	if remoteWord.MatchString(s) {
		return ""
	}
	return s
}

// place maps a Place (or a bare PostalAddress, or a text address) onto ours.
// said is false when it named nothing at all; an empty place with said true
// is one that only said "remote". Countries as ISO codes when they read as one.
func place(v any) (job.Place, bool) {
	var a map[string]any
	if s, ok := v.(string); ok {
		a = map[string]any{"addressLocality": s}
	} else if p := obj(v); p != nil {
		switch addr := p["address"].(type) {
		case map[string]any:
			a = addr
		case string:
			a = map[string]any{"addressLocality": addr}
		default:
			a = p
		}
	}
	if a == nil {
		return job.Place{}, false
	}
	country := a["addressCountry"]
	if c := obj(country); c != nil {
		country = c["name"]
	}
	fields := [3]string{textOf(a["addressLocality"]), textOf(a["addressRegion"]), textOf(country)}
	out := job.Place{AddressLocality: notRemote(fields[0]), AddressRegion: notRemote(fields[1])}
	if c := notRemote(fields[2]); c != "" {
		out.AddressCountry = text.CountryCode(c)
		if out.AddressCountry == "" {
			out.AddressCountry = c
		}
	}
	return out, out != (job.Place{}) || fields != [3]string{}
}

// applicantCountries reads applicantLocationRequirements: Country / AdministrativeArea items, kept only when they name a country.
func applicantCountries(v any) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range list(v) {
		name := ""
		if s, ok := r.(string); ok {
			name = textOf(s)
		} else {
			name = textOf(obj(r)["name"])
		}
		if code := text.CountryCode(name); name != "" && code != "" && !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out
}

// ── sitemaps ────────────────────────────────────────────────────────────────

// SitemapPage is one page a sitemap lists.
type SitemapPage struct {
	URL     string
	Lastmod string
}

// Sitemap is what a sitemap lists: pages (urlset) and further sitemaps (sitemapindex).
type Sitemap struct {
	Pages    []SitemapPage
	Sitemaps []string
}

var (
	sitemapIndex = regexp.MustCompile(`(?i)<(?:[a-z0-9]+:)?sitemapindex[\s>]`)
	urlset       = regexp.MustCompile(`(?i)<(?:[a-z0-9]+:)?urlset[\s>]`)
	sitemapEntry = regexp.MustCompile(`(?is)<sitemap>(.*?)</sitemap>`)
	urlEntry     = regexp.MustCompile(`(?is)<url>(.*?)</url>`)
	locTag       = regexp.MustCompile(`(?is)<loc>(.*?)</loc>`)
	lastmodTag   = regexp.MustCompile(`(?is)<lastmod>(.*?)</lastmod>`)
	cdataWrap    = regexp.MustCompile(`(?s)^\s*<!\[CDATA\[(.*?)\]\]>\s*$`)
	httpsURL     = regexp.MustCompile(`(?i)^https://`)
)

// ParseSitemap reads a sitemap's <loc>s, up to max entries (a sitemap may hold
// 50,000; the rest are ignored). Text that isn't a sitemap (no <urlset> or
// <sitemapindex>: an error page, a login wall) is a fail.Shape, so it never
// reads as an empty list.
func ParseSitemap(xml string, max int) (Sitemap, error) {
	var out Sitemap
	index := sitemapIndex.MatchString(xml)
	if !index && !urlset.MatchString(xml) {
		return out, fail.Shapef("not a sitemap (no <urlset> or <sitemapindex>)")
	}
	entries := urlEntry
	if index {
		entries = sitemapEntry
	}
	for _, m := range entries.FindAllStringSubmatch(xml, -1) {
		if len(out.Pages)+len(out.Sitemaps) >= max {
			break
		}
		loc := cdata(firstGroup(locTag, m[1]))
		if loc == "" || !httpsURL.MatchString(loc) {
			continue
		}
		if index {
			out.Sitemaps = append(out.Sitemaps, loc)
		} else {
			out.Pages = append(out.Pages, SitemapPage{URL: loc, Lastmod: cdata(firstGroup(lastmodTag, m[1]))})
		}
	}
	return out, nil
}

func firstGroup(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func cdata(s string) string {
	return strings.TrimSpace(text.DecodeEntities(cdataWrap.ReplaceAllString(s, "$1")))
}
