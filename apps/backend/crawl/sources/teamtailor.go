package sources

// Teamtailor: the careers site's RSS feed carries every job with its full
// text and remote status; its JSON Feed carries the same jobs as schema.org
// JobPostings, with the pay the RSS leaves out (on the job page's markup too).
//
//	GET https://{host}/jobs.rss   the first 100 jobs, then ?offset=100, 200...
//	GET https://{host}/jobs.json  the first page, then each page's next_url
//
// Boards are keyed by careers host (career.teamtailor.com, {slug}.teamtailor.com or a custom domain).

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
	"app/crawl/site"
	"app/crawl/text"
)

const (
	teamtailorGap = time.Second
	// The feed's documented default page; ?offset=N reads the next ones.
	teamtailorPageSize = 100
	// A safety stop: 50 pages (5,000 jobs) is far beyond any real board. A
	// board that reaches it is read in part (FetchNew's Partial), so the jobs
	// past it stay open.
	teamtailorMaxPages = 50
)

// Teamtailor's remoteStatus: fully, hybrid, onsite, or none (not set; seen
// beside "onsite" in the same feed). "temporary" (remote for now) says nothing
// lasting either.
var teamtailorWorkplace = map[string]job.WorkplaceType{"fully": job.Remote, "hybrid": job.Hybrid, "onsite": job.Onsite}

var _ = register(&Source{
	ID:           job.Teamtailor,
	GlobalJobIDs: true,
	Gap:          teamtailorGap,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey), a couple at once.
	PaceByDomain: true,
	MaxInFlight:  2,
	Validate:     text.CheckHost,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		found, err := teamtailorAll(ctx, h, company)
		return found.Jobs, err
	},
	// Every job comes with its text, so nothing is skipped: FetchNew is here to say when the list was read in part.
	FetchNew: func(ctx context.Context, h *fetch.Client, company string, _ Known, _ int) (NewJobs, error) {
		return teamtailorAll(ctx, h, company)
	},
	// The RSS alone: the pay feed adds no job.
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, _ Known) ([]string, bool, error) {
		feed, partial, err := teamtailorRSS(ctx, h, company)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, len(feed.items))
		for i, it := range feed.items {
			ids[i] = it.guid
		}
		return ids, partial, nil
	},
	// A careers site links its company's homepage by name ("oatly.com"). One
	// on the company's own domain needs no request: its jobs' URLs are on it.
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			html, err := h.Text(ctx, "https://"+company+"/", fetch.Gap(teamtailorGap))
			if err != nil {
				return AtsProfile{}, err
			}
			return AtsProfile{Website: site.SelfNamedLink(html)}, nil
		},
	},
})

type teamtailorPlace struct{ city, country string }

type teamtailorItem struct {
	guid, title, link, description, pubDate, remoteStatus, department string
	locations                                                         []teamtailorPlace
}

type teamtailorFeed struct {
	// The channel title: the company's name.
	name  string
	items []teamtailorItem
}

func teamtailorAll(ctx context.Context, h *fetch.Client, company string) (NewJobs, error) {
	feed, partial, err := teamtailorRSS(ctx, h, company)
	if err != nil {
		return NewJobs{}, err
	}
	pay, err := teamtailorPay(ctx, h, company)
	if err != nil {
		return NewJobs{}, err
	}
	jobs := make([]job.Posting, len(feed.items))
	for i, it := range feed.items {
		jobs[i] = it.posting(company, feed.name, pay)
	}
	return NewJobs{Jobs: jobs, Partial: partial}, nil
}

// teamtailorRSS is every job in the RSS, up to teamtailorMaxPages (partial when the list goes on past them).
func teamtailorRSS(ctx context.Context, h *fetch.Client, company string) (teamtailorFeed, bool, error) {
	var out teamtailorFeed
	at := map[string]int{}
	partial := true
	for page := 0; page < teamtailorMaxPages; page++ {
		// The bare URL is CDN-cached and fast; any query string is slow (~15s)
		// and sometimes 503s, so only ask for more pages when the first one is full.
		u := "https://" + company + "/jobs.rss"
		if page > 0 {
			u += fmt.Sprintf("?offset=%d", page*teamtailorPageSize)
		}
		body, err := h.Text(ctx, u, fetch.Gap(teamtailorGap))
		if err != nil {
			return teamtailorFeed{}, false, err
		}
		feed, err := parseTeamtailorRSS(body)
		if err != nil {
			return teamtailorFeed{}, false, err
		}
		if out.name == "" {
			out.name = feed.name
		}
		before := len(at)
		for _, it := range feed.items {
			if i, seen := at[it.guid]; seen {
				out.items[i] = it // the last one read wins, in its first place
				continue
			}
			at[it.guid] = len(out.items)
			out.items = append(out.items, it)
		}
		// A short page is the last one.
		if len(feed.items) < teamtailorPageSize {
			partial = false
			break
		}
		// One that only repeats what we have means offset was ignored: what lies past the first page is unknown.
		if len(at) == before {
			break
		}
	}
	return out, partial, nil
}

// teamtailorPayRead is what the JSON Feed said: each job's pay by its RSS
// guid (the feed's item id), and every job it listed.
type teamtailorPayRead struct {
	pay  map[string]*job.Salary
	seen map[string]bool
}

// teamtailorJSONItem is one JSON Feed item: its id is the RSS guid, its JobPosting has the pay.
type teamtailorJSONItem struct {
	ID         any `json:"id"`
	JobPosting any `json:"_jobposting"`
}

// teamtailorPay is each job's pay from the JSON Feed's JobPostings, following
// its next_url (on this host) up to teamtailorMaxPages. The jobs come from
// the RSS: a feed that fails part way gives what it read, never a failed
// board (only a stop of the whole check is an error); a job it didn't reach
// keeps its stored pay.
func teamtailorPay(ctx context.Context, h *fetch.Client, company string) (teamtailorPayRead, error) {
	read := teamtailorPayRead{pay: map[string]*job.Salary{}, seen: map[string]bool{}}
	u := "https://" + company + "/jobs.json"
	for page := 0; u != "" && page < teamtailorMaxPages; page++ {
		var feed struct {
			Items   json.RawMessage `json:"items"`
			NextURL any             `json:"next_url"`
		}
		err := h.JSON(ctx, u, &feed, fetch.Gap(teamtailorGap))
		var items []teamtailorJSONItem
		if err == nil {
			items, err = text.List[teamtailorJSONItem](feed.Items, "Teamtailor jobs.json items")
		}
		if err != nil {
			if fail.Stopped(err) {
				return teamtailorPayRead{}, err
			}
			break
		}
		for _, it := range items {
			id, _ := it.ID.(string)
			if id == "" {
				continue
			}
			read.seen[id] = true
			if jp, ok := it.JobPosting.(map[string]any); ok {
				if s := ld.Salary(jp["baseSalary"]); s != nil {
					read.pay[id] = s
				}
			}
		}
		u = teamtailorNext(u, feed.NextURL, company)
	}
	return read, nil
}

// teamtailorNext is the next page's URL when it is https on this board's host, else "".
func teamtailorNext(current string, next any, company string) string {
	s, _ := next.(string)
	if s == "" {
		return ""
	}
	base, err := url.Parse(current)
	if err != nil {
		return ""
	}
	n, err := base.Parse(s)
	if err != nil || n.Scheme != "https" || n.Host != company {
		return ""
	}
	return n.String()
}

func (it teamtailorItem) posting(company, name string, pay teamtailorPayRead) job.Posting {
	p := job.Posting{
		Source:               job.Teamtailor,
		Company:              company,
		Identifier:           it.guid,
		Title:                it.title,
		Description:          text.HTMLToText(it.description),
		URL:                  it.link,
		DatePosted:           teamtailorDate(it.pubDate),
		BaseSalary:           pay.pay[it.guid],
		HiringOrganization:   job.Organization{Name: name},
		OccupationalCategory: it.department,
		WorkplaceType:        teamtailorWorkplace[it.remoteStatus],
	}
	if !pay.seen[it.guid] {
		p.Unread = []job.KeptField{job.KeepSalary}
	}
	for _, l := range it.locations {
		if pl := (job.Place{AddressLocality: l.city, AddressCountry: l.country}); pl != (job.Place{}) {
			p.JobLocation = append(p.JobLocation, pl)
		}
	}
	return p
}

var (
	rssRoot    = regexp.MustCompile(`<rss[\s>]`)
	rssChannel = regexp.MustCompile(`<channel[\s>]`)
	rssItem    = regexp.MustCompile(`<item>([\s\S]*?)</item>`)
	ttLocation = regexp.MustCompile(`<tt:location>([\s\S]*?)</tt:location>`)
	cdataWhole = regexp.MustCompile(`^\s*<!\[CDATA\[([\s\S]*?)\]\]>\s*$`)
	rssTags    = map[string]*regexp.Regexp{}
)

func init() {
	for _, name := range []string{"title", "guid", "link", "description", "pubDate", "remoteStatus", "tt:department", "tt:city", "tt:country"} {
		rssTags[name] = regexp.MustCompile(`<` + regexp.QuoteMeta(name) + `(?:\s[^>]*)?>([\s\S]*?)</` + regexp.QuoteMeta(name) + `>`)
	}
}

// parseTeamtailorRSS reads the items of a Teamtailor jobs.rss. Small regexes: the feed is flat and machine-written.
func parseTeamtailorRSS(xml string) (teamtailorFeed, error) {
	// An error page (HTML, 200) has no items either: only a feed can say "no jobs".
	if !rssRoot.MatchString(xml) || !rssChannel.MatchString(xml) {
		return teamtailorFeed{}, fail.Shapef("Teamtailor jobs.rss is not an RSS feed")
	}
	head, _, _ := strings.Cut(xml, "<item>")
	feed := teamtailorFeed{name: rssTag(head, "title")}
	for _, m := range rssItem.FindAllStringSubmatch(xml, -1) {
		body := m[1]
		it := teamtailorItem{guid: rssTag(body, "guid"), title: rssTag(body, "title"), link: rssTag(body, "link")}
		if it.guid == "" || it.title == "" || it.link == "" {
			continue
		}
		it.description = rssTag(body, "description")
		it.pubDate = rssTag(body, "pubDate")
		it.remoteStatus = strings.ToLower(rssTag(body, "remoteStatus"))
		it.department = rssTag(body, "tt:department")
		for _, loc := range ttLocation.FindAllStringSubmatch(body, -1) {
			it.locations = append(it.locations, teamtailorPlace{city: rssTag(loc[1], "tt:city"), country: rssTag(loc[1], "tt:country")})
		}
		feed.items = append(feed.items, it)
	}
	return feed, nil
}

// rssTag is the text of the first <name> in xml (CDATA or entity-escaped), "" when absent or empty.
func rssTag(xml, name string) string {
	m := rssTags[name].FindStringSubmatch(xml)
	if m == nil {
		return ""
	}
	if c := cdataWhole.FindStringSubmatch(m[1]); c != nil {
		return strings.TrimSpace(c[1])
	}
	return strings.TrimSpace(text.DecodeEntities(m[1]))
}

// teamtailorDate is an RSS date ("Tue, 09 Dec 2026 10:15:00 +0100") as an ISO
// date-time in UTC with milliseconds, as JavaScript's Date wrote it; "" when unreadable.
func teamtailorDate(v string) string {
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", time.RFC3339Nano} {
		if t, err := time.Parse(layout, v); err == nil {
			return isoMillis(t)
		}
	}
	return ""
}
