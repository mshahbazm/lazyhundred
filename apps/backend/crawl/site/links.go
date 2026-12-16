package site

import (
	"regexp"

	"github.com/dlclark/regexp2"
	"strings"
	"time"

	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

// PageGap is the gap between two requests to a job site's page host (careers.smartrecruiters.com, jobs.lever.co, …).
const PageGap = time.Second

// MostCommon is the value seen most often (first seen wins a tie), ignoring "".
func MostCommon(values []string) string {
	counts := map[string]int{}
	best := ""
	for _, v := range values {
		if v == "" {
			continue
		}
		counts[v]++
	}
	seen := map[string]bool{}
	for _, v := range values {
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		if best == "" || counts[v] > counts[best] {
			best = v
		}
	}
	return best
}

// WebsiteFromJobs is the domain most of these jobs name as the company's (sameAs first, then their own pages' host).
func WebsiteFromJobs(jobs []job.Posting) string {
	from := make([]string, len(jobs))
	for i, j := range jobs {
		from[i] = WebsiteFrom(j.HiringOrganization.SameAs)
	}
	if w := MostCommon(from); w != "" {
		return w
	}
	for i, j := range jobs {
		from[i] = BareDomain(j.URL)
	}
	return MostCommon(from)
}

// A domain written in text: after a scheme, "www." or an email's "@".
var mention = regexp.MustCompile(`(?i)(?:https?://|\bwww\.|@)((?:[a-z0-9-]+\.)+[a-z]{2,})`)

// WebsiteFromText is the company's website from its ads' own text: the
// domains they mention (links, www.…, email addresses) that name the board
// (DomainNamesBoard); exactly one, else "". An agency's or staffing firm's
// ads name its clients: never read. No request.
func WebsiteFromText(texts []string, company, name string) string {
	if rules.EmployerKindFrom(name, texts) != "" {
		return ""
	}
	named := map[string]bool{}
	only := ""
	for _, t := range texts {
		for _, m := range mention.FindAllStringSubmatch(t, -1) {
			d := BareDomain(m[1])
			if d != "" && !named[d] && DomainNamesBoard(d, company, name) {
				named[d] = true
				only = d
			}
		}
	}
	if len(named) != 1 {
		return ""
	}
	return only
}

// A board id's parts that are never the company: a careers host's first label, a Lever region.
var genericIDPart = regexp.MustCompile(`(?i)^(www|careers?|jobs?|karriere|jobb|rekry|apply|join|eu|us)$`)

var (
	idSeparators   = regexp.MustCompile(`[:./]`)
	trailingNumber = regexp.MustCompile(`\d+$`)
)

// idWord is the company's word in a board id: "acme", "eu:acme" → "acme", "jobs.acme.se" → "acme", "acme/wd5/Ext" → "acme".
func idWord(company string) string {
	for _, part := range idSeparators.Split(company, -1) {
		if part != "" && !genericIDPart.MatchString(part) {
			return part
		}
	}
	return ""
}

// DomainNamesBoard: a domain names a board when its label (or, for a
// careers-only domain, its company part: SiteName) is the board id's company
// word without a trailing number ("transperfect4" → transperfect.com), or the
// company name's first words run together, 4+ letters ("Channable B.V." →
// channable.nl). Never a looser prefix.
func DomainNamesBoard(domain, company, name string) bool {
	label := SiteName(domain)
	if label == "" {
		label = SiteLabel(domain)
	}
	if len([]rune(label)) < 3 {
		return false
	}
	if label == trailingNumber.ReplaceAllString(notLetterOrDigit.ReplaceAllString(strings.ToLower(idWord(company)), ""), "") {
		return true
	}
	if len([]rune(label)) < 4 {
		return false
	}
	run := ""
	for _, w := range notLetterOrDigit.Split(strings.ToLower(name), -1) {
		if w == "" {
			continue
		}
		run += w
		if run == label {
			return true
		}
	}
	return false
}

// Anchor is one link on a page.
type Anchor struct {
	Href  string
	Attrs string
	Text  string
}

var (
	hrefAttr = regexp.MustCompile(`(?i)\bhref\s*=\s*["']([^"']+)["']`)
	absolute = regexp.MustCompile(`(?i)^https?://`)
	anyTag   = regexp.MustCompile(`<[^>]*>`)
	spaceRun = text.SpaceRun
)

// anchorTag: a link's text is read up to 2,000 characters (RE2 caps repeats at 1,000, so regexp2).
var anchorTag = regexp2.MustCompile(`<a\b([^>]*)>([\s\S]{0,2000}?)</a>`, regexp2.ECMAScript|regexp2.IgnoreCase)

// Anchors are every absolute http(s) link on a page: its address, its tag's attributes, its text.
func Anchors(html string) []Anchor {
	var out []Anchor
	for m, _ := anchorTag.FindStringMatch(html); m != nil; m, _ = anchorTag.FindNextMatch(m) {
		attrs, inner := m.GroupByNumber(1).String(), m.GroupByNumber(2).String()
		h := hrefAttr.FindStringSubmatch(attrs)
		if h == nil || !absolute.MatchString(h[1]) {
			continue
		}
		t := text.Trim(spaceRun.ReplaceAllString(text.DecodeEntities(anyTag.ReplaceAllString(inner, " ")), " "))
		out = append(out, Anchor{Href: text.DecodeEntities(h[1]), Attrs: attrs, Text: t})
	}
	return out
}

// CompanyLinks are the links on a page that could be a company's website (not a job site's own pages, not social sites, not a profile path).
func CompanyLinks(html string) []Anchor {
	var out []Anchor
	for _, a := range Anchors(html) {
		if WebsiteFrom(a.Href) != "" {
			out = append(out, a)
		}
	}
	return out
}

var bareAddress = regexp.MustCompile(`(?i)^[\w.-]+\.[a-z]{2,}/?$`)

// SelfNamedLink is a link whose text is its own address ("oatly.com", "www.kry.se/"): how a careers site names its company's homepage.
func SelfNamedLink(html string) string {
	for _, a := range Anchors(html) {
		s := WebsiteFrom(a.Href)
		if s != "" && len([]rune(a.Text)) < 80 && BareDomain(a.Text) == s && bareAddress.MatchString(absolute.ReplaceAllString(a.Text, "")) {
			return a.Href
		}
	}
	return ""
}
