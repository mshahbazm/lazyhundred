// Package shapes knows where each job site hosts its company boards, and how
// to cut the company id out of one URL. Every way of finding companies reads
// URLs through this one list: Common Crawl queries it by host, job texts and
// careers pages match against it. A new site: add its shape here and every
// way finds it.
package shapes

import (
	"net/url"
	"regexp"
	"strings"

	"app/crawl/job"
	"app/crawl/sources"
)

// Path slugs are case-insensitive except SmartRecruiters (BoschGroup) and
// Workday's and Oracle's site names (NVIDIAExternalCareerSite): crawl.feeds is
// unique on lower(slug) except for these.
var CaseKept = map[job.ATS]bool{job.SmartRecruiters: true, job.Workday: true, job.Oracle: true}

// Sites whose company id is a whole careers host (Teamtailor, Zoho Recruit outside .com).
var hostKeyed = map[job.ATS]bool{job.Teamtailor: true, job.ZohoRecruit: true}

// Found is one company board on one site, as found somewhere.
type Found struct {
	Source  job.ATS
	Company string
}

// Key is "source:company".
func (f Found) Key() string { return string(f.Source) + ":" + f.Company }

// Kind says where boards live on a shape's host.
type Kind int

const (
	// Path: boards live at exactly host/{company}….
	Path Kind = iota
	// Domain: boards live on {company}.host (any subdomain of it).
	Domain
)

// Shape is one host a site keeps boards on.
type Shape struct {
	Source job.ATS
	Host   string
	Kind   Kind
	// Company is the company id in one URL on this host, or "" when the URL isn't a board.
	Company func(u *url.URL) string
	// MatchOnly: for matching (job texts, careers pages) only: too broad to list from Common Crawl, or not a board page.
	MatchOnly bool
}

// Words that sit where a company id goes but are the vendor's own pages.
var notCompanies = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields("www app api apps admin help support docs status blog careers career jobs job embed static assets cdn mail email login signin signup auth sso oauth marketplace partners partner developer developers dev staging sandbox demo test info about www2 static1 images img media files go v1 v2 j p o apply widget widgets resources sr-jobs oneclick-ui") {
		m[w] = true
	}
	return m
}()

func decode(s string) string {
	d, err := url.PathUnescape(s)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(d)
}

// segments are the path's non-empty segments, decoded.
func segments(u *url.URL) []string { return segmentsOf(u.EscapedPath()) }

func segmentsOf(path string) []string {
	var out []string
	for _, s := range strings.Split(path, "/") {
		if s != "" {
			out = append(out, decode(s))
		}
	}
	return out
}

func firstSegment(u *url.URL) string {
	parts := strings.SplitN(strings.TrimPrefix(u.EscapedPath(), "/"), "/", 2)
	return decode(parts[0])
}

// subdomain is the label before suffix in the host (acme in acme.recruitee.com), lowercased.
func subdomain(u *url.URL, suffix string) string {
	host := strings.ToLower(u.Hostname())
	if !strings.HasSuffix(host, "."+suffix) {
		return ""
	}
	label := host[:len(host)-len(suffix)-1]
	if strings.Contains(label, ".") {
		return ""
	}
	return label
}

func onSubdomain(suffix string) func(*url.URL) string {
	return func(u *url.URL) string { return subdomain(u, suffix) }
}

// after is the segment after prefix (a path like /v0/postings/), when the path starts with it.
func after(prefix string) func(*url.URL) string {
	return func(u *url.URL) string {
		p := u.EscapedPath()
		if !strings.HasPrefix(strings.ToLower(p), prefix) {
			return ""
		}
		return decode(strings.SplitN(p[len(prefix):], "/", 2)[0])
	}
}

func prefixed(prefix string, company func(*url.URL) string) func(*url.URL) string {
	return func(u *url.URL) string {
		if c := company(u); c != "" {
			return prefix + c
		}
		return ""
	}
}

func greenhouseBoard(u *url.URL) string {
	// boards.greenhouse.io/embed/job_board?for={slug} (also the embed script: /embed/job_board/js?for=)
	if seg := firstSegment(u); seg != "embed" {
		return seg
	}
	return u.Query().Get("for")
}

// Workable: apply.workable.com/{slug}, its widget API (/api/v1/widget/accounts/{slug},
// /api/v3/accounts/{slug}), and old {slug}.workable.com pages that redirect there.
func workableBoard(u *url.URL) string {
	for _, f := range []func(*url.URL) string{after("/api/v1/widget/accounts/"), after("/api/v3/accounts/")} {
		if c := f(u); c != "" {
			return c
		}
	}
	return firstSegment(u)
}

// Gem: jobs.gem.com/{slug}; a board Gem closed stays listed as "_offboarded_{n}_{t}".
func gemBoard(u *url.URL) string {
	seg := firstSegment(u)
	if strings.HasPrefix(seg, "_offboarded_") {
		return ""
	}
	return seg
}

var (
	localeSegment   = regexp.MustCompile(`(?i)^[a-z]{2}(-[a-z]{2,4})?$`)
	ripplingOwnPath = regexp.MustCompile(`(?i)^(internal|api|_next|static)$`)
)

// Rippling: ats.rippling.com/{slug}/jobs (sometimes after a locale, /en-GB/{slug}/jobs) and the board's JSON (/api/v2/board/{slug}/jobs).
func ripplingBoard(u *url.URL) string {
	for _, f := range []func(*url.URL) string{after("/api/v2/board/"), after("/api/v1/board/")} {
		if c := f(u); c != "" {
			return c
		}
	}
	s := segments(u)
	// A two-letter board (ats.rippling.com/ab/jobs) is a board, not a locale.
	if len(s) > 1 && localeSegment.MatchString(s[0]) && s[1] != "jobs" {
		s = s[1:]
	}
	// Rippling's own paths (robots.txt keeps us out of /internal/).
	if len(s) == 0 || ripplingOwnPath.MatchString(s[0]) {
		return ""
	}
	return s[0]
}

// Paylocity: recruiting.paylocity.com/recruiting/jobs/All/{guid}[/Company-Name] (also /List/{guid},
// and the board's feed /recruiting/v2/api/feed/jobs/{guid}).
func paylocityBoard(u *url.URL) string {
	s := segmentsOf(strings.ToLower(u.EscapedPath()))
	at := func(i int) string {
		if i < len(s) {
			return s[i]
		}
		return ""
	}
	if at(0) != "recruiting" {
		return ""
	}
	if at(1) == "jobs" && (at(2) == "all" || at(2) == "list") {
		return at(3)
	}
	if at(1) == "v2" && at(2) == "api" && at(3) == "feed" && at(4) == "jobs" {
		return at(5)
	}
	return ""
}

// UKG (UltiPro): {host}/{tenant}/JobBoard/{board guid}/…; a tenant on recruiting2 keeps its host in the id.
func ukgBoard(prefix string) func(*url.URL) string {
	return func(u *url.URL) string {
		s := segments(u)
		if len(s) < 3 || s[0] == "" || s[2] == "" || strings.ToLower(s[1]) != "jobboard" {
			return ""
		}
		return strings.ToLower(prefix + s[0] + "/" + s[2])
	}
}

// Jobvite: jobs.jobvite.com/{slug}/…, and older links under /careers/{slug}/….
func jobviteBoard(u *url.URL) string {
	s := segments(u)
	if len(s) == 0 {
		return ""
	}
	if strings.ToLower(s[0]) == "careers" {
		if len(s) > 1 {
			return s[1]
		}
		return ""
	}
	return s[0]
}

// zohoRegion: Zoho Recruit outside .com, where the company id is the whole host.
func zohoRegion(suffix string) Shape {
	return Shape{Source: job.ZohoRecruit, Host: suffix, Kind: Domain, Company: func(u *url.URL) string {
		if subdomain(u, suffix) == "" {
			return ""
		}
		return strings.ToLower(u.Hostname())
	}}
}

func oracleBoard(u *url.URL) string  { return sources.OracleCompanyFromURL(u.String()) }
func workdayBoard(u *url.URL) string { return sources.WorkdayCompanyFromURL(u.String()) }

// All is every board shape we know.
var All = func() []Shape {
	s := []Shape{
		{Source: job.Greenhouse, Host: "boards.greenhouse.io", Kind: Path, Company: greenhouseBoard},
		{Source: job.Greenhouse, Host: "job-boards.greenhouse.io", Kind: Path, Company: greenhouseBoard},
		{Source: job.Greenhouse, Host: "boards-api.greenhouse.io", Kind: Path, Company: after("/v1/boards/"), MatchOnly: true},
		{Source: job.Lever, Host: "jobs.lever.co", Kind: Path, Company: firstSegment},
		{Source: job.Lever, Host: "jobs.eu.lever.co", Kind: Path, Company: prefixed("eu:", firstSegment)},
		{Source: job.Lever, Host: "api.lever.co", Kind: Path, Company: after("/v0/postings/"), MatchOnly: true},
		{Source: job.Lever, Host: "api.eu.lever.co", Kind: Path, Company: prefixed("eu:", after("/v0/postings/")), MatchOnly: true},
		{Source: job.Ashby, Host: "jobs.ashbyhq.com", Kind: Path, Company: firstSegment},
		{Source: job.Ashby, Host: "api.ashbyhq.com", Kind: Path, Company: after("/posting-api/job-board/"), MatchOnly: true},
		{Source: job.Workable, Host: "apply.workable.com", Kind: Path, Company: workableBoard},
		// (MatchOnly: as a Common Crawl domain query it would list all of apply. and jobs.workable.com again)
		{Source: job.Workable, Host: "workable.com", Kind: Domain, Company: onSubdomain("workable.com"), MatchOnly: true},
		{Source: job.SmartRecruiters, Host: "jobs.smartrecruiters.com", Kind: Path, Company: firstSegment},
		{Source: job.SmartRecruiters, Host: "careers.smartrecruiters.com", Kind: Path, Company: firstSegment},
		{Source: job.SmartRecruiters, Host: "api.smartrecruiters.com", Kind: Path, Company: after("/v1/companies/"), MatchOnly: true},
		{Source: job.Manatal, Host: "careers-page.com", Kind: Path, Company: firstSegment},
		{Source: job.Recruitee, Host: "recruitee.com", Kind: Domain, Company: onSubdomain("recruitee.com")},
		{Source: job.BambooHR, Host: "bamboohr.com", Kind: Domain, Company: onSubdomain("bamboohr.com")},
		{Source: job.Breezy, Host: "breezy.hr", Kind: Domain, Company: onSubdomain("breezy.hr")},
		{Source: job.Personio, Host: "jobs.personio.com", Kind: Domain, Company: onSubdomain("jobs.personio.com")},
		{Source: job.Personio, Host: "jobs.personio.de", Kind: Domain, Company: onSubdomain("jobs.personio.de")},
		{Source: job.JazzHR, Host: "applytojob.com", Kind: Domain, Company: onSubdomain("applytojob.com")},
		// Teamtailor feeds are keyed by the whole careers host.
		{Source: job.Teamtailor, Host: "teamtailor.com", Kind: Domain, Company: func(u *url.URL) string {
			if subdomain(u, "teamtailor.com") == "" {
				return ""
			}
			return strings.ToLower(u.Hostname())
		}},
		{Source: job.ZohoRecruit, Host: "zohorecruit.com", Kind: Domain, Company: onSubdomain("zohorecruit.com")},
		zohoRegion("zohorecruit.eu"),
		zohoRegion("zohorecruit.in"),
		zohoRegion("zohorecruit.com.au"),
		zohoRegion("zohorecruit.jp"),
		{Source: job.Workday, Host: "myworkdayjobs.com", Kind: Domain, Company: workdayBoard},
		{Source: job.Pinpoint, Host: "pinpointhq.com", Kind: Domain, Company: onSubdomain("pinpointhq.com")},
		{Source: job.Gem, Host: "jobs.gem.com", Kind: Path, Company: gemBoard},
		{Source: job.Gem, Host: "api.gem.com", Kind: Path, Company: after("/job_board/v0/"), MatchOnly: true},
		// iCIMS: the company id is the board host's whole first label (careers-gdms.icims.com → careers-gdms).
		{Source: job.ICIMS, Host: "icims.com", Kind: Domain, Company: onSubdomain("icims.com")},
		{Source: job.Join, Host: "join.com", Kind: Path, Company: after("/companies/")},
		// Oracle: matched on any oraclecloud.com host; listed from Common Crawl only on
		// the Fusion hosts' own domains (all of oraclecloud.com is mostly other services).
		{Source: job.Oracle, Host: "oraclecloud.com", Kind: Domain, Company: oracleBoard, MatchOnly: true},
	}
	for _, host := range []string{"fa.oraclecloud.com", "fa.us2.oraclecloud.com", "fa.us6.oraclecloud.com", "fa.em2.oraclecloud.com", "fa.em3.oraclecloud.com", "fa.ap1.oraclecloud.com", "fa.ocs.oraclecloud.com"} {
		s = append(s, Shape{Source: job.Oracle, Host: host, Kind: Domain, Company: oracleBoard})
	}
	return append(s,
		Shape{Source: job.Rippling, Host: "ats.rippling.com", Kind: Path, Company: ripplingBoard},
		Shape{Source: job.Paylocity, Host: "recruiting.paylocity.com", Kind: Path, Company: paylocityBoard},
		Shape{Source: job.UKG, Host: "recruiting.ultipro.com", Kind: Path, Company: ukgBoard("")},
		Shape{Source: job.UKG, Host: "recruiting2.ultipro.com", Kind: Path, Company: ukgBoard("recruiting2:")},
		Shape{Source: job.Jobvite, Host: "jobs.jobvite.com", Kind: Path, Company: jobviteBoard},
	)
}()

// CleanCompany is a usable company id for this site, or "": not the vendor's own page, and valid for its reader.
func CleanCompany(source job.ATS, company string) string {
	if company == "" {
		return ""
	}
	// A careers site on the company's own host (careers.acme.com on Teamtailor) is keyed by
	// that whole host: its first label is the company's word, not the vendor's.
	ownHost := false
	if hostKeyed[source] {
		ownHost = true
		for _, s := range All {
			if s.Source == source && strings.HasSuffix(strings.ToLower(company), "."+s.Host) {
				ownHost = false
				break
			}
		}
	}
	bare := strings.ToLower(strings.SplitN(strings.TrimPrefix(company, "eu:"), ".", 2)[0])
	if !ownHost && notCompanies[bare] {
		return ""
	}
	r, err := sources.For(source)
	if err != nil || r.Validate(company) != nil {
		return ""
	}
	if CaseKept[source] {
		return company
	}
	return strings.ToLower(company)
}

// CompanyVia is the board this URL belongs to through one shape (the Common Crawl way already knows which).
func CompanyVia(shape Shape, raw string) (Found, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return Found{}, false
	}
	c := CleanCompany(shape.Source, shape.Company(u))
	return Found{Source: shape.Source, Company: c}, c != ""
}

func (s Shape) matches(host string) bool {
	if s.Kind == Path {
		return host == s.Host
	}
	return strings.HasSuffix(host, "."+s.Host)
}

// CompanyFromURL is the board any URL belongs to; ok is false when it isn't on a site we read.
func CompanyFromURL(raw string) (Found, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return Found{}, false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	for _, s := range All {
		if !s.matches(host) {
			continue
		}
		if c := CleanCompany(s.Source, s.Company(u)); c != "" {
			return Found{Source: s.Source, Company: c}, true
		}
	}
	return Found{}, false
}

var (
	// A URL in free text or HTML: absolute or protocol-relative (script src="//…").
	urlInText = regexp.MustCompile("(?i)(?:https?:)?//[a-z0-9][a-z0-9.-]*\\.[a-z]{2,}(?::\\d+)?(?:[/?#][^\\s\"'<>()\\\\`]*)?")
	// A cheap first look, so long texts without any site host skip the URL work.
	anyHost = func() *regexp.Regexp {
		hosts := make([]string, len(All))
		for i, s := range All {
			hosts[i] = regexp.QuoteMeta(s.Host)
		}
		return regexp.MustCompile("(?i)" + strings.Join(hosts, "|"))
	}()
	sentenceEnd = regexp.MustCompile(`[.,;:!?]+$`)
)

// CompaniesInText is every board linked from a text or an HTML page, once each, in the order first seen.
func CompaniesInText(text string) []Found {
	if text == "" || !anyHost.MatchString(text) {
		return nil
	}
	seen := map[string]int{}
	var out []Found
	for _, m := range urlInText.FindAllString(text, -1) {
		// HTML escapes & in attributes; a trailing dot or comma ends a sentence, not the URL.
		raw := sentenceEnd.ReplaceAllString(strings.ReplaceAll(m, "&amp;", "&"), "")
		if strings.HasPrefix(raw, "//") {
			raw = "https:" + raw
		}
		if f, ok := CompanyFromURL(raw); ok {
			if i, dup := seen[f.Key()]; dup {
				out[i] = f
				continue
			}
			seen[f.Key()] = len(out)
			out = append(out, f)
		}
	}
	return out
}
