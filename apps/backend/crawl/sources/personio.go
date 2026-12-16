package sources

// Personio: the careers page's list (search.json) says which positions are
// open; the XML feed, under the same ids, gives their bodies and dates (the
// feed also carries positions published to job boards only, whose page is a
// 404). Some companies switch the feed off (404); search.json with a language
// then gives the bodies. Some accounts have no search.json at all (404) while
// the feed lists jobs: the feed is then the open set. .com is the canonical
// host (.de serves the same).
//
//	GET https://{slug}.jobs.personio.com/search.json[?language=de|en]
//	GET https://{slug}.jobs.personio.com/xml
//
// Offices are labels there; a label naming a place the rules can't settle
// keeps the country stated for it before, else gets it from one job page's
// JobPosting (SettlePlaces).
//
//	GET https://{slug}.jobs.personio.com/job/{id}

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/ld"
	"app/crawl/rules"
	"app/crawl/site"
	"app/crawl/text"
)

// *.jobs.personio.com is shared by every Personio customer.
const personioGap = 750 * time.Millisecond

// Job pages read for one office's address at most (a job closed since the list was read is skipped).
const personioOfficePageTries = 3

var personioImprint = regexp.MustCompile(`(?i)^(impressum|imprint|legal notice|mentions l[ée]gales|aviso legal|colofon)$`)

var _ = register(&Source{
	ID:           job.Personio,
	GlobalJobIDs: true,
	Gap:          personioGap,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey), a couple at once.
	PaceByDomain: true,
	MaxInFlight:  2,
	Validate:     text.CheckSlug,
	FetchJobs:    personioFetchJobs,
	SettlePlaces: personioSettlePlaces,
	// The careers page's list alone (the feed's, for an account without one):
	// the audit needs ids, not bodies or office addresses.
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, _ Known) ([]string, bool, error) {
		open, err := personioOpen(ctx, h, company, nil)
		if err != nil {
			return nil, false, err
		}
		var ids []string
		if open.fromFeed {
			for _, p := range open.feed {
				ids = append(ids, p.id)
			}
		} else {
			for _, j := range open.shown {
				ids = append(ids, string(j.ID))
			}
		}
		return ids, false, nil
	},
	// The careers page names no website, but its footer links the company's imprint on it.
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			html, err := h.Text(ctx, personioBase(company)+"/", fetch.Gap(personioGap))
			if err != nil {
				return AtsProfile{}, err
			}
			for _, a := range site.CompanyLinks(html) {
				if personioImprint.MatchString(a.Text) {
					return AtsProfile{Website: a.Href}, nil
				}
			}
			return AtsProfile{}, nil
		},
	},
})

func personioBase(company string) string {
	return "https://" + url.PathEscape(company) + ".jobs.personio.com"
}

// personioPosition is one position, from either the XML feed or search.json.
type personioPosition struct {
	id, name, office  string
	additionalOffices []string
	department        string
	subcompany        string
	employmentType    string
	schedule          string
	createdAt         string
	// HTML.
	description string
}

type personioSearchJob struct {
	ID             numberOrText `json:"id"`
	Name           string       `json:"name"`
	Office         string       `json:"office"`
	Offices        []string     `json:"offices"`
	Department     string       `json:"department"`
	Subcompany     string       `json:"subcompany"`
	EmploymentType string       `json:"employment_type"`
	Schedule       string       `json:"schedule"`
	Description    string       `json:"description"`
}

// personioSearch is the careers page's positions (search.json; bodies only with a language).
func personioSearch(ctx context.Context, h *fetch.Client, company, query string) ([]personioSearchJob, error) {
	var raw json.RawMessage
	if err := h.JSON(ctx, personioBase(company)+"/search.json"+query, &raw, fetch.Gap(personioGap)); err != nil {
		return nil, err
	}
	return text.List[personioSearchJob](raw, "Personio search.json")
}

func personioFetchJobs(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
	// The careers page's list decides which positions are open: the XML feed
	// also carries positions published to job boards only, whose page (the link
	// we keep) answers 404 (thermondo: 18 of 177, 2026-12-09), and leaves out a
	// few the page lists (6 there).
	feed, err := personioFeed(ctx, h, company)
	if err != nil {
		return nil, err
	}
	open, err := personioOpen(ctx, h, company, &feed)
	if err != nil {
		return nil, err
	}
	// An account without search.json: the feed is all there is (bodies included).
	if open.fromFeed {
		return personioUnsettledUnread(personioPostings(company, open.feed)), nil
	}
	byID := make(map[string]personioPosition, len(feed))
	for _, p := range feed {
		byID[p.id] = p
	}
	// The page's own title: the feed's is in the company's default language,
	// which a renamed job may still carry under its old name (1komma5grad
	// 2910243, 2026-12-09).
	positions := make([]personioPosition, len(open.shown))
	for i, j := range open.shown {
		if fed, ok := byID[string(j.ID)]; ok {
			fed.name = j.Name
			positions[i] = fed
		} else {
			positions[i] = j.position()
		}
	}
	// search.json has bodies only with a language, and each language leaves out
	// postings written only in another: German (most Personio companies'
	// default), then English, fill the gaps.
	for _, lang := range []string{"de", "en"} {
		if !slices.ContainsFunc(positions, func(p personioPosition) bool { return p.description == "" }) {
			break
		}
		found, err := personioSearch(ctx, h, company, "?language="+lang)
		if err != nil {
			return nil, err
		}
		bodies := make(map[string]string, len(found))
		for _, j := range found {
			bodies[string(j.ID)] = j.Description
		}
		for i := range positions {
			if positions[i].description == "" {
				positions[i].description = bodies[positions[i].id]
			}
		}
	}
	return personioUnsettledUnread(personioPostings(company, positions)), nil
}

// personioFeed is the XML feed's positions; none when the company switched the feed off (search.json then gives the bodies).
func personioFeed(ctx context.Context, h *fetch.Client, company string) ([]personioPosition, error) {
	body, err := h.Text(ctx, personioBase(company)+"/xml", fetch.Gap(personioGap))
	if err != nil {
		if fail.Is404(err) {
			return nil, nil
		}
		return nil, err
	}
	return parsePersonioXML(body)
}

// personioOpenList is the open positions: the careers page's (shown), or the feed's (fromFeed).
type personioOpenList struct {
	shown    []personioSearchJob
	feed     []personioPosition
	fromFeed bool
}

// personioOpen is the open positions: the careers page's list; for an account
// that has none (search.json answers 404) while the XML feed lists positions,
// the feed. An empty list while the feed still lists positions means the
// company switched its hosted page off, not that every job closed: a
// fail.Shape, so the check fails and nothing is closed. Both gone: the board
// is (fail.NotFound). feed: the feed already read (nil: read it if needed).
func personioOpen(ctx context.Context, h *fetch.Client, company string, feed *[]personioPosition) (personioOpenList, error) {
	shown, err := personioSearch(ctx, h, company, "")
	var gone *fail.NotFound
	if err != nil && !errors.As(err, &gone) {
		return personioOpenList{}, err
	}
	if len(shown) > 0 {
		return personioOpenList{shown: shown}, nil
	}
	var fed []personioPosition
	if feed != nil {
		fed = *feed
	} else if fed, err = personioFeed(ctx, h, company); err != nil {
		return personioOpenList{}, err
	}
	if gone != nil {
		if len(fed) > 0 {
			return personioOpenList{feed: fed, fromFeed: true}, nil
		}
		return personioOpenList{}, gone
	}
	if len(fed) > 0 {
		return personioOpenList{}, fail.Shapef("Personio search.json lists no jobs while /xml lists %d", len(fed))
	}
	return personioOpenList{}, nil
}

func (j personioSearchJob) position() personioPosition {
	p := personioPosition{
		id:             string(j.ID),
		name:           j.Name,
		office:         j.Office,
		department:     j.Department,
		subcompany:     j.Subcompany,
		employmentType: j.EmploymentType,
		schedule:       j.Schedule,
		description:    j.Description,
	}
	// office is offices joined with commas: use the list when there is one.
	if len(j.Offices) > 0 {
		p.office, p.additionalOffices = j.Offices[0], j.Offices[1:]
	}
	return p
}

var (
	personioRoot        = regexp.MustCompile(`<workzag-jobs[\s/>]`)
	personioPositionTag = regexp.MustCompile(`<position>([\s\S]*?)</position>`)
	personioDescsBlock  = regexp.MustCompile(`<jobDescriptions>([\s\S]*?)</jobDescriptions>`)
	personioOfficesBlk  = regexp.MustCompile(`<additionalOffices>([\s\S]*?)</additionalOffices>`)
	personioDescTag     = regexp.MustCompile(`<jobDescription>([\s\S]*?)</jobDescription>`)
	personioOfficeTag   = regexp.MustCompile(`<office>([\s\S]*?)</office>`)
	xmlCDATA            = regexp.MustCompile(`<!\[CDATA\[([\s\S]*?)\]\]>`)
	personioTags        = map[string]*regexp.Regexp{}
)

func init() {
	for _, name := range []string{"id", "name", "value", "office", "department", "subcompany", "employmentType", "schedule", "createdAt"} {
		personioTags[name] = regexp.MustCompile(`<` + name + `>([\s\S]*?)</` + name + `>`)
	}
}

// xmlText is an XML node's text: CDATA kept as is, everything else entity-decoded, trimmed.
func xmlText(raw string) string {
	var out strings.Builder
	last := 0
	for _, m := range xmlCDATA.FindAllStringSubmatchIndex(raw, -1) {
		out.WriteString(text.DecodeEntities(raw[last:m[0]]))
		out.WriteString(raw[m[2]:m[3]])
		last = m[1]
	}
	out.WriteString(text.DecodeEntities(raw[last:]))
	return strings.TrimSpace(out.String())
}

func personioTag(xml, name string) string {
	if m := personioTags[name].FindStringSubmatch(xml); m != nil {
		return xmlText(m[1])
	}
	return ""
}

// replaceFirstMatch removes the first match of re in s, as JavaScript's replace with a plain regex does.
func replaceFirstMatch(re *regexp.Regexp, s string) string {
	if loc := re.FindStringIndex(s); loc != nil {
		return s[:loc[0]] + s[loc[1]:]
	}
	return s
}

// parsePersonioXML reads the positions of a Personio /xml feed.
func parsePersonioXML(xml string) ([]personioPosition, error) {
	// An error page has no positions either: only the feed itself can say "no jobs".
	if !personioRoot.MatchString(xml) {
		return nil, fail.Shapef("Personio /xml is not its job feed (no <workzag-jobs>)")
	}
	var out []personioPosition
	for _, m := range personioPositionTag.FindAllStringSubmatch(xml, -1) {
		p := m[1]
		// Nested blocks reuse <name> and <office>, so read them apart from the rest.
		var descriptions, offices string
		if d := personioDescsBlock.FindStringSubmatch(p); d != nil {
			descriptions = d[1]
		}
		if o := personioOfficesBlk.FindStringSubmatch(p); o != nil {
			offices = o[1]
		}
		own := replaceFirstMatch(personioOfficesBlk, replaceFirstMatch(personioDescsBlock, p))
		pos := personioPosition{id: personioTag(own, "id"), name: personioTag(own, "name")}
		if pos.id == "" || pos.name == "" {
			continue
		}
		var body strings.Builder
		for _, d := range personioDescTag.FindAllStringSubmatch(descriptions, -1) {
			if heading := personioTag(d[1], "name"); heading != "" {
				body.WriteString("<h3>" + heading + "</h3>")
			}
			body.WriteString(personioTag(d[1], "value"))
		}
		pos.description = body.String()
		for _, o := range personioOfficeTag.FindAllStringSubmatch(offices, -1) {
			if t := xmlText(o[1]); t != "" {
				pos.additionalOffices = append(pos.additionalOffices, t)
			}
		}
		pos.office = personioTag(own, "office")
		pos.department = personioTag(own, "department")
		pos.subcompany = personioTag(own, "subcompany")
		pos.employmentType = personioTag(own, "employmentType")
		pos.schedule = personioTag(own, "schedule")
		pos.createdAt = personioTag(own, "createdAt")
		out = append(out, pos)
	}
	return out, nil
}

var (
	personioFull      = regexp.MustCompile(`(?i)full|vollzeit`)
	personioPart      = regexp.MustCompile(`(?i)part|teilzeit`)
	personioPermanent = regexp.MustCompile(`(?i)permanent`)
)

// personioEmployment: schedule says full/part-time (search.json localizes it:
// Vollzeit/Teilzeit); employmentType says permanent/intern/freelance/temporary/…
func personioEmployment(employmentType, schedule string) []job.EmploymentType {
	var out []job.EmploymentType
	add := func(t job.EmploymentType) {
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	if personioFull.MatchString(schedule) {
		add(job.FullTime)
	}
	if personioPart.MatchString(schedule) {
		add(job.PartTime)
	}
	// "permanent" says nothing about hours, so only the other kinds count.
	if !personioPermanent.MatchString(employmentType) {
		for _, t := range rules.EmploymentTypeFromLabel(employmentType) {
			add(t)
		}
	}
	return out
}

func personioPostings(company string, positions []personioPosition) []job.Posting {
	out := make([]job.Posting, len(positions))
	for i, p := range positions {
		j := job.Posting{
			Source:               job.Personio,
			Company:              company,
			Identifier:           p.id,
			Title:                strings.TrimSpace(p.name),
			Description:          text.HTMLToText(p.description),
			URL:                  "https://" + company + ".jobs.personio.com/job/" + p.id,
			DatePosted:           strings.TrimSpace(p.createdAt),
			HiringOrganization:   job.Organization{Name: strings.TrimSpace(p.subcompany)},
			EmploymentType:       personioEmployment(p.employmentType, p.schedule),
			OccupationalCategory: strings.TrimSpace(p.department),
		}
		// Personio's office is a free label ("Berlin", "Remote Norway"), kept as written.
		for _, o := range append([]string{p.office}, p.additionalOffices...) {
			o = strings.TrimSpace(o)
			if o != "" && !slices.ContainsFunc(j.JobLocation, func(pl job.Place) bool { return pl.AddressLocality == o }) {
				j.JobLocation = append(j.JobLocation, job.Place{AddressLocality: o})
			}
		}
		out[i] = j
	}
	return out
}

// personioUnsettled is, per job id, the office labels the place rules can't
// settle. The feeds name each office only by its label ("Kempten im Allgäu",
// a village; or "Remote", "Sonstiges", which name no place: those get no
// country, as the page's address for them is the company's).
func personioUnsettled(jobs []job.Posting) map[string][]string {
	out := make(map[string][]string, len(jobs))
	for _, j := range rules.LocateJobs(jobs) {
		var labels []string
		for _, p := range j.JobLocation {
			if p.AddressCountry == "" && p.AddressLocality != "" && !rules.NamesNoPlace(p.AddressLocality) {
				labels = append(labels, p.AddressLocality)
			}
		}
		out[j.Identifier] = labels
	}
	return out
}

// personioUnsettledUnread marks a job's places Unread when some office in them
// is unsettled, so the crawler first gives each the country stated for its
// label before (keepStored).
func personioUnsettledUnread(jobs []job.Posting) []job.Posting {
	unsettled := personioUnsettled(jobs)
	for i := range jobs {
		if len(unsettled[jobs[i].Identifier]) > 0 {
			jobs[i].Unread = []job.KeptField{job.KeepLocation}
		}
	}
	return jobs
}

// personioSettlePlaces looks up each office label still without a country
// (none stated before: a new or renamed office, or one whose last read
// failed) once per check until it settles: the address on one page of a job
// at that office (its JobPosting's jobLocation, one per office, in the feed's
// order; a job at that office alone first; a page gone since the list was
// read tries the next). A read that fails leaves the label for the next
// check, never fails the board.
func personioSettlePlaces(ctx context.Context, h *fetch.Client, company string, jobs []job.Posting) ([]job.Posting, error) {
	unsettled := personioUnsettled(jobs)
	country := map[string]string{}
	var offices []string
	for _, j := range jobs {
		for _, o := range unsettled[j.Identifier] {
			if !slices.Contains(offices, o) {
				offices = append(offices, o)
			}
		}
	}
	for _, office := range offices {
		var at []job.Posting
		for _, j := range jobs {
			if slices.Contains(unsettled[j.Identifier], office) {
				at = append(at, j)
			}
		}
		sort.SliceStable(at, func(a, b int) bool { return len(at[a].JobLocation) < len(at[b].JobLocation) })
		for _, j := range at[:min(len(at), personioOfficePageTries)] {
			html, err := h.Text(ctx, personioBase(company)+"/job/"+url.PathEscape(j.Identifier), fetch.Gap(personioGap))
			if err != nil {
				if fail.Stopped(err) {
					return nil, err
				}
				if fail.Is404(err) {
					continue // closed since the list was read
				}
				break // the next check asks again
			}
			places := personioPagePlaces(html)
			if len(places) != len(j.JobLocation) {
				break // not one per office: can't tell which is which
			}
			idx := slices.IndexFunc(j.JobLocation, func(p job.Place) bool { return p.AddressLocality == office })
			if idx >= 0 {
				if code := personioOfficeCountry(places[idx]); code != "" {
					country[office] = code
				}
			}
			break
		}
	}
	if len(country) == 0 {
		return jobs, nil
	}
	out := make([]job.Posting, len(jobs))
	for i, j := range jobs {
		if slices.ContainsFunc(j.JobLocation, func(p job.Place) bool { return p.AddressCountry == "" && country[p.AddressLocality] != "" }) {
			j.JobLocation = slices.Clone(j.JobLocation)
			for k, p := range j.JobLocation {
				if c := country[p.AddressLocality]; p.AddressCountry == "" && c != "" {
					j.JobLocation[k].AddressCountry = c
				}
			}
		}
		out[i] = j
	}
	return out, nil
}

// personioPagePlaces is the jobLocation of a job page's first JobPosting, as a
// list (one entry, nil, when the page has none: it then matches only a job
// at one office, and gives no country).
func personioPagePlaces(html string) []any {
	postings := ld.JobPostings(html)
	if len(postings) == 0 {
		return []any{nil}
	}
	if l, ok := postings[0]["jobLocation"].([]any); ok {
		return l
	}
	return []any{postings[0]["jobLocation"]}
}

// personioOfficeCountry is a JobPosting Place's address country, as an ISO code.
func personioOfficeCountry(place any) string {
	p, _ := place.(map[string]any)
	address, _ := p["address"].(map[string]any)
	if c := text.Str(address["addressCountry"]); c != "" {
		return text.CountryCode(c)
	}
	return ""
}
