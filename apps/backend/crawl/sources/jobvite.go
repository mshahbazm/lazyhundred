package sources

// Jobvite: each customer's careers site is jobs.jobvite.com/{slug}; its jobs,
// in full, are in the account's public XML feed, addressed by the account's
// code (qLHaVfwh), which the careers page names.
//
//	GET https://jobs.jobvite.com/{slug}/jobs                  the careers page: the account code (getCompanyId)
//	GET https://app.jobvite.com/CompanyJobs/Xml.aspx?c={code}  every open job with its text, category, type, place, date
//
// The company id is the slug, lowercased (Jobvite's slugs are lowercase: a
// link written capitalised is refused like an unknown one). An unknown or
// closed site redirects to http://search.jobvite.com/?invalid=1. A job posted
// in several places is one <job> plus a child per extra place (<parentId>):
// merged into one job. The careers page lists the same jobs (its search pages,
// 50 a page, count them), but its job pages don't all carry JSON-LD (Nutanix's
// are noindex, without it), so the feed is the one read. app.jobvite.com
// answers 429 (Cloudflare 1015) to a few requests in a row: one feed every
// jobviteFeedGap. Neither path is closed by robots.txt (jobs.jobvite.com has
// none). Job ids are Jobvite's platform-wide codes.

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/site"
	"app/crawl/text"
)

const (
	jobviteSite    = "https://jobs.jobvite.com"
	jobviteFeed    = "https://app.jobvite.com/CompanyJobs/Xml.aspx"
	jobviteSiteGap = time.Second
	// One feed request every 3 s was refused after the third; every ~20 s, none were (2026-12-10).
	jobviteFeedGap      = 15 * time.Second
	jobviteMaxPageBytes = 16 << 20
)

var (
	jobviteAccount     = regexp.MustCompile(`CompanyId\(\)\s*\{\s*return\s*'([A-Za-z0-9]{4,20})'`)
	jobviteFeedRoot    = regexp.MustCompile(`^\s*(<\?xml[^>]*\?>\s*)?<result[\s/>]`)
	jobviteJob         = regexp.MustCompile(`(?s)<job>(.*?)</job>`)
	jobviteCDATA       = regexp.MustCompile(`(?s)^\s*<!\[CDATA\[(.*?)\]\]>\s*$`)
	jobviteTitle       = regexp.MustCompile(`(?i)<title>([^<]{1,200})`)
	jobviteCareersAt   = regexp.MustCompile(`(?i)^careers\s+(at|with)\s+`)
	jobviteCareersTail = regexp.MustCompile(`(?i)\s*[-–|:]?\s*(careers|jobs)$`)
	jobviteRemote      = regexp.MustCompile(`(?i)^remote$`)
	jobviteUSAorUAE    = regexp.MustCompile(`(?i)^(usa|uae)$`)
	jobviteDate        = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)
	jobviteTags        = map[string]*regexp.Regexp{}
)

func init() {
	for _, name := range []string{"id", "parentId", "location", "title", "description", "date", "jobtype", "category"} {
		jobviteTags[name] = regexp.MustCompile(`(?s)<` + name + `>(.*?)</` + name + `>`)
	}
}

var jobvite = register(&Source{
	ID:           job.Jobvite,
	GlobalJobIDs: true,
	Gap:          jobviteSiteGap,
	// Every account's feed is on one host with a tight limit: more checks at once only queue on its gap.
	MaxInFlight: 2,
	Validate:    text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		page, err := jobviteCareersPage(ctx, h, company)
		if err != nil {
			return nil, err
		}
		m := jobviteAccount.FindStringSubmatch(page)
		if m == nil {
			return nil, fail.Shapef("Jobvite careers page names no account code")
		}
		xml, err := h.Text(ctx, jobviteFeed+"?c="+url.QueryEscape(m[1]), fetch.Gap(jobviteFeedGap), fetch.Header("Accept", "application/xml"))
		if err != nil {
			return nil, err
		}
		return parseJobviteFeed(company, xml)
	},
	// From the careers page: its title names the company ("Egnyte Careers",
	// "Careers at Acme"), and the domain most of its links go to is the
	// company's site (its menu is the site's: Nutanix's).
	Profile: &Profile{
		Gives: []ProfileField{GivesName, GivesWebsite},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			page, err := jobviteCareersPage(ctx, h, company)
			if err != nil {
				return AtsProfile{}, err
			}
			var p AtsProfile
			if m := jobviteTitle.FindStringSubmatch(page); m != nil {
				name := jobviteCareersAt.ReplaceAllString(strings.TrimSpace(text.DecodeEntities(m[1])), "")
				p.Name = strings.TrimSpace(jobviteCareersTail.ReplaceAllString(name, ""))
			}
			links := site.CompanyLinks(page)
			domains := make([]string, len(links))
			for i, a := range links {
				domains[i] = site.BareDomain(a.Href)
			}
			if d := site.MostCommon(domains); d != "" {
				p.Website = "https://" + d + "/"
			}
			return p, nil
		},
	},
})

// jobviteCareersPage is the careers page; fail.NotFound when Jobvite sends the
// slug to its "invalid" search page (over http, so never fetched: the client's
// fail.NotHTTPS names where it pointed).
func jobviteCareersPage(ctx context.Context, h *fetch.Client, company string) (string, error) {
	pageURL := jobviteSite + "/" + url.PathEscape(strings.ToLower(company)) + "/jobs"
	gone := func(to string) bool {
		u, err := url.Parse(to)
		if err != nil {
			return false
		}
		return u.Hostname() != "jobs.jobvite.com" || u.Query().Has("invalid")
	}
	page, err := h.Page(ctx, pageURL, jobviteMaxPageBytes, fetch.Gap(jobviteSiteGap), fetch.Header("Accept", "text/html"))
	if err != nil {
		var nh *fail.NotHTTPS
		if errors.As(err, &nh) && gone(nh.URL) {
			return "", &fail.NotFound{URL: pageURL}
		}
		return "", err
	}
	if gone(page.URL) {
		return "", &fail.NotFound{URL: pageURL}
	}
	if page.Cut {
		return "", fail.Shapef("Jobvite careers page over %d bytes", jobviteMaxPageBytes)
	}
	return page.Text, nil
}

// jobviteTag is the text of a job's <name> element: CDATA kept as-is,
// everything else entity-decoded, trimmed.
func jobviteTag(xml, name string) string {
	m := jobviteTags[name].FindStringSubmatch(xml)
	if m == nil {
		return ""
	}
	if c := jobviteCDATA.FindStringSubmatch(m[1]); c != nil {
		return strings.TrimSpace(c[1])
	}
	return strings.TrimSpace(text.DecodeEntities(m[1]))
}

// parseJobviteFeed reads the account's XML feed: one job per <job>, a child
// (<parentId>) adding its place to its parent.
func parseJobviteFeed(company, xml string) ([]job.Posting, error) {
	xml = strings.TrimPrefix(xml, "\ufeff")
	// An error page has no jobs either: only the feed itself can say "no jobs".
	if !jobviteFeedRoot.MatchString(xml) {
		return nil, fail.Shapef("Jobvite feed is not its job list (no <result>)")
	}
	var ids []string
	jobs := map[string]*job.Posting{}
	type child struct {
		parent string
		place  *job.Place
	}
	var extra []child
	for _, m := range jobviteJob.FindAllStringSubmatch(xml, -1) {
		j := m[1]
		id := jobviteTag(j, "id")
		place, remote := jobvitePlace(jobviteTag(j, "location"))
		if parent := jobviteTag(j, "parentId"); parent != "" {
			extra = append(extra, child{parent, place})
			continue
		}
		title := jobviteTag(j, "title")
		if id == "" || title == "" {
			continue
		}
		u := jobviteSite + "/" + company + "/job/" + id
		p := &job.Posting{
			Source:      job.Jobvite,
			Company:     company,
			Identifier:  id,
			Title:       title,
			Description: text.HTMLToText(jobviteTag(j, "description")),
			URL:         u,
			ApplyURL:    u + "/apply",
			DatePosted:  jobviteISODate(jobviteTag(j, "date")),
			// "FT - Full Time", "Full-Time", "Evergreen"
			EmploymentType:       rules.EmploymentTypeFromLabel(jobviteTag(j, "jobtype")),
			JobLocation:          []job.Place{},
			OccupationalCategory: jobviteTag(j, "category"),
		}
		if place != nil {
			p.JobLocation = append(p.JobLocation, *place)
		}
		if remote {
			p.WorkplaceType = job.Remote
		}
		if _, dup := jobs[id]; !dup {
			ids = append(ids, id)
		}
		jobs[id] = p
	}
	// A child adds its place to its job (an "also in" place, never a remote flag of its own).
	for _, c := range extra {
		p := jobs[c.parent]
		if p == nil || c.place == nil {
			continue
		}
		have := false
		for _, q := range p.JobLocation {
			have = have || q == *c.place
		}
		if !have {
			p.JobLocation = append(p.JobLocation, *c.place)
		}
	}
	out := make([]job.Posting, len(ids))
	for i, id := range ids {
		out[i] = *jobs[id]
	}
	return out, nil
}

// jobvitePlace reads "Mountain View, CA, United States", "Remote, India",
// "Poznań, Poland, Poland": the last part is the country when it names one; a
// leading "Remote" says remote.
func jobvitePlace(raw string) (*job.Place, bool) {
	var parts []string
	for _, s := range strings.Split(raw, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	remote := len(parts) > 0 && jobviteRemote.MatchString(parts[0])
	if remote {
		parts = parts[1:]
	}
	// Not a two-letter part: after a city that is a state ("Boston, MA"), never Morocco.
	country := ""
	if n := len(parts); n > 0 {
		last := parts[n-1]
		if (utf8.RuneCountInString(last) > 3 || jobviteUSAorUAE.MatchString(last)) && text.CountryCode(last) != "" {
			country = last
			parts = parts[:n-1]
		}
	}
	// A country written twice ("Poland, Poland") or as the only place name ("Hong Kong, Hong Kong").
	var rest []string
	for _, p := range parts {
		if country == "" || text.CountryCode(p) != text.CountryCode(country) {
			rest = append(rest, p)
		}
	}
	var p job.Place
	if len(rest) > 0 {
		p.AddressLocality = rest[0]
	}
	if len(rest) > 1 {
		p.AddressRegion = strings.Join(rest[1:], ", ")
	}
	p.AddressCountry = country
	if p == (job.Place{}) {
		return nil, remote
	}
	return &p, remote
}

// jobviteISODate reads "11/17/2026" (month first) as "2026-11-17".
func jobviteISODate(v string) string {
	m := jobviteDate.FindStringSubmatch(v)
	if m == nil {
		return ""
	}
	pad := func(s string) string {
		if len(s) == 1 {
			return "0" + s
		}
		return s
	}
	return m[3] + "-" + pad(m[1]) + "-" + pad(m[2])
}
