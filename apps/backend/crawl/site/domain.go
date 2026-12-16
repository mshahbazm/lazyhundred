// Package site says what counts as a company's website (one bare domain per
// company, shared by the crawler, the website finder and the careers-page
// way) and reads the links on a page. Two employers with one website are
// merged into one, so a wrong website here is a wrong merge: when in doubt,
// the answer is "".
package site

import (
	"net/netip"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// parsed is a host split by the Public Suffix List, its private part included.
type parsed struct {
	domain, suffix, label string
}

func parse(host string) (parsed, bool) {
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return parsed{}, false
	}
	suffix, _ := publicsuffix.PublicSuffix(host)
	domain, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil || domain == "" || suffix == "" || domain == suffix {
		return parsed{}, false
	}
	return parsed{domain: domain, suffix: suffix, label: strings.TrimSuffix(domain, "."+suffix)}, true
}

// Names reserved for tests and documentation (RFC 2606, RFC 6761): nobody's website.
var reservedTLD = regexp.MustCompile(`\.(test|invalid|localhost|example|local)$`)

// BareDomain is the registrable domain of a host the company owns (a job
// page's host, a domain from a list, a stored website):
// "https://careers.Pavago.co.uk/x" → "pavago.co.uk". The Public Suffix List
// decides, its private part included, so a site on a hosting suffix is its own
// domain ("acme.github.io", never "github.io"). Junk, IPs, a job site's host,
// and hosts many companies share → "". The path is ignored: for a URL someone
// claims is the company's website, use WebsiteFrom.
func BareDomain(hostOrURL string) string {
	host := hostOf(hostOrURL)
	if host == "" || reservedTLD.MatchString(host) || atsHost.MatchString(host) || shared(host) {
		return ""
	}
	p, ok := parse(host)
	// example.com, example.co.uk…: documentation and demo boards' placeholder, never a company.
	if !ok || p.label == "example" || shared(p.domain) {
		return ""
	}
	return p.domain
}

var notLetterOrDigit = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// SiteLabel is a website's own label, the company's name as its domain spells
// it, letters and digits only: "huawei.com" → "huawei", "charlie-health.co.uk" → "charliehealth".
func SiteLabel(website string) string {
	p, _ := parse(hostOf(website))
	return notLetterOrDigit.ReplaceAllString(strings.ToLower(p.label), "")
}

// What a company puts before its name in a careers-only domain, longest first.
var careersWords = []string{"komwerkenbij", "werkenbij", "werkenvoor", "careersat", "carreiras", "karriere", "carriere", "careers", "career", "jobsat", "joinus", "workat", "rekry", "jobs", "jobb"}

const minSiteName = 5

// SiteName is the company's part of a careers-only domain's label, after a
// leading careers word, when 5+ letters are left: "careersatwagenborg.com" →
// "wagenborg", "werkenbijbmdadvies.nl" → "bmdadvies"; else "" ("jobsity.com").
// Matched only whole, never as a prefix.
func SiteName(website string) string {
	label := SiteLabel(website)
	for _, w := range careersWords {
		if strings.HasPrefix(label, w) {
			// The longest careers word the label starts with decides ("careersatwsp" is "careersat" + "wsp", too short).
			if rest := label[len(w):]; len(rest) >= minSiteName {
				return rest
			}
			return ""
		}
	}
	return ""
}

// WebsiteFrom is a company's website from a URL that names it (schema.org
// sameAs, a site's "company website" field, a logo link): only a
// homepage-like address counts, since a profile path on someone else's host
// ("xing.com/pages/acme", "amazon.com/stores/acme") names that host, not the
// company. Then as BareDomain.
func WebsiteFrom(raw string) string {
	u := toURL(raw)
	if u == nil || !homepageLike(u.EscapedPath()) {
		return ""
	}
	return BareDomain(u.Hostname())
}

var hasScheme = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*://`)

func toURL(raw string) *url.URL {
	s := strings.TrimSpace(raw)
	if s == "" || strings.ContainsAny(s, " \t\n\r\f\v") {
		return nil
	}
	if !hasScheme.MatchString(s) {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return nil
	}
	return u
}

func hostOf(raw string) string {
	u := toURL(raw)
	if u == nil {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if !strings.Contains(host, ".") {
		return ""
	}
	return host
}

var (
	// "/", "/en", "/en-us/home", "/about", "/index.html": a site's front pages.
	locale       = regexp.MustCompile(`(?i)^[a-z]{2}([-_][a-z]{2,4})?$`)
	indexPage    = regexp.MustCompile(`(?i)^index\.(html?|php|aspx?)$`)
	ownCareers   = regexp.MustCompile(`(?i)^(careers?|jobs?)$`)
	profileStart = regexp.MustCompile(`^[@~+!]`)
	// Path segments that start someone's page on a shared host.
	profileSegment = regexp.MustCompile(`(?i)^(company|companies|in|pub|app|apps|shop|shops|store|stores|pages?|profiles?|u|user|users|people|person|members?|groups?|org|orgs|organi[sz]ations?|channel|c|p|r|s|t|vendors?|sellers?|brands?|employers?|jobs?|careers?|forms?|d|view|share|go|link|links|redirect|out|l|showcase|school|biz|places?|maps?|listing|listings)$`)
)

const (
	maxSegments = 2
	maxSegment  = 30
)

// homepageLike: at most two short segments after a locale, none of them a profile prefix; or one careers page.
func homepageLike(path string) bool {
	var segments []string
	for _, s := range strings.Split(path, "/") {
		if s == "" {
			continue
		}
		if d, err := url.PathUnescape(s); err == nil {
			s = d
		}
		segments = append(segments, s)
	}
	if n := len(segments); n > 0 && indexPage.MatchString(segments[n-1]) {
		segments = segments[:n-1]
	}
	if len(segments) > 0 && locale.MatchString(segments[0]) {
		segments = segments[1:]
	}
	// A lone careers page ("acme.com/careers", "/en/jobs") is the site's own: a shared host's would name someone after it.
	if len(segments) == 1 && ownCareers.MatchString(segments[0]) {
		return true
	}
	if len(segments) > maxSegments {
		return false
	}
	for _, s := range segments {
		if len([]rune(s)) > maxSegment || profileStart.MatchString(s) || profileSegment.MatchString(s) {
			return false
		}
	}
	return true
}

// shared says whether the host is (under) one many companies share.
func shared(host string) bool {
	for h := host; strings.Contains(h, "."); h = h[strings.IndexByte(h, '.')+1:] {
		if sharedHosts[h] {
			return true
		}
	}
	return false
}
