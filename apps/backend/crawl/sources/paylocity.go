package sources

// Paylocity: every customer's board is one page on one host, its jobs in the
// page's own data; each job's text is on its own page, as schema.org JSON-LD.
//
//	GET https://recruiting.paylocity.com/recruiting/jobs/All/{guid}   the list (window.pageData: Jobs, LogoHref)
//	GET https://recruiting.paylocity.com/Recruiting/Jobs/Details/{id}  one job (JSON-LD: text, date, address, employer)
//
// The company id is the board's GUID, lowercased. Job ids are one
// platform-wide sequence (Details/{id} carries no board). A board that no
// longer exists, and a closed job, redirect to /Recruiting/jobs/JobNotFound.
// The host has no robots.txt. A check reads the page only of jobs we don't
// have yet (FetchNew); internal-only jobs (IsInternal) are left out.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/ld"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	paylocityOrigin = "https://recruiting.paylocity.com"
	// Every board is on one host.
	paylocityGap = time.Second
	// Pages read per check for new jobs (~3.5 minutes); the rest wait for the next turn.
	paylocityMaxDetails = 200
	// A board page is ~0.6 KB a job; past this it isn't one we can read whole.
	paylocityMaxPageBytes = 48 << 20
	// Pages in a row without a JobPosting, before any had one, that end a
	// check: the pages changed (a job closed since the list was read lands on a
	// page without one too, so a few are skipped).
	paylocityMaxEmptyFirst = 3
)

var (
	paylocityGUID       = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	paylocityNotFound   = regexp.MustCompile(`(?i)/JobNotFound\b`)
	paylocityPageScript = regexp.MustCompile(`(?m)window\.pageData\s*=\s*(\{.*\});\s*$`)
	paylocityJobType    = regexp.MustCompile(`(?i)<div class="job-listing-header">\s*Job Type\s*</div>\s*<div>([^<]{1,80})</div>`)
)

var paylocity = register(&Source{
	ID:           job.Paylocity,
	GlobalJobIDs: true,
	Gap:          paylocityGap,
	// Every board shares the one host: past a couple at once, checks only queue on its gap.
	MaxInFlight: 2,
	Validate: func(company string) error {
		if !paylocityGUID.MatchString(company) {
			return fmt.Errorf("invalid Paylocity board (a lowercase GUID): %q", company)
		}
		return nil
	},
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		got, err := paylocityFetchNew(ctx, h, company, IDs{}, 0)
		return got.Jobs, err
	},
	FetchNew: paylocityFetchNew,
	// The board's header logo links to the company's site, when the customer set one.
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			data, err := paylocityBoard(ctx, h, company)
			if err != nil {
				return AtsProfile{}, err
			}
			return AtsProfile{Website: strings.TrimSpace(data.LogoHref)}, nil
		},
	},
})

// paylocityListed is one job in the board page's data.
type paylocityListed struct {
	JobID            float64 `json:"JobId"`
	JobTitle         string  `json:"JobTitle"`
	IsInternal       bool    `json:"IsInternal"`
	IsRemote         bool    `json:"IsRemote"`
	HiringDepartment string  `json:"HiringDepartment"`
	PublishedDate    string  `json:"PublishedDate"`
}

func (l paylocityListed) id() string { return strconv.FormatFloat(l.JobID, 'f', -1, 64) }

type paylocityPageData struct {
	Jobs     json.RawMessage `json:"Jobs"`
	LogoHref string          `json:"LogoHref"`
}

// paylocityFetchNew reads the board's list and the pages of jobs we don't hold.
// (The TS reader ignored maxDetails; a board's first check is meant to read
// at most that many, so it is honoured here.)
func paylocityFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	data, err := paylocityBoard(ctx, h, company)
	if err != nil {
		return NewJobs{}, err
	}
	all, err := text.List[paylocityListed](data.Jobs, "Paylocity Jobs")
	if err != nil {
		return NewJobs{}, err
	}
	var ids, unchanged, fresh []string
	byID := map[string]paylocityListed{}
	for _, j := range all {
		if j.IsInternal || j.JobID == 0 {
			continue
		}
		id := j.id()
		if _, dup := byID[id]; !dup {
			ids = append(ids, id)
		}
		byID[id] = j
	}
	for _, id := range ids {
		if known.Has(id) {
			unchanged = append(unchanged, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	take, more := DetailTurn(fresh, paylocityMaxDetails, maxDetails)
	var jobs []job.Posting
	empty := 0
	for _, id := range take {
		p, ok, err := paylocityDetail(ctx, h, company, byID[id])
		if err != nil {
			return NewJobs{}, err
		}
		if ok {
			jobs = append(jobs, p)
		} else if len(jobs) == 0 {
			if empty++; empty >= paylocityMaxEmptyFirst {
				return NewJobs{}, fail.Shapef("Paylocity job pages show no JobPosting: %s", company)
			}
		}
	}
	return NewJobs{Jobs: jobs, Unchanged: unchanged, More: more}, nil
}

// paylocityBoard is the board page's data; fail.NotFound when Paylocity sends it to its "job not found" page.
func paylocityBoard(ctx context.Context, h *fetch.Client, company string) (paylocityPageData, error) {
	page, err := h.Page(ctx, paylocityOrigin+"/recruiting/jobs/All/"+company, paylocityMaxPageBytes, fetch.Gap(paylocityGap), fetch.Header("Accept", "text/html"))
	if err != nil {
		return paylocityPageData{}, err
	}
	if u, err := url.Parse(page.URL); err == nil && paylocityNotFound.MatchString(u.Path) {
		return paylocityPageData{}, &fail.NotFound{URL: page.URL}
	}
	if page.Cut {
		return paylocityPageData{}, fail.Shapef("Paylocity board page over %d bytes", paylocityMaxPageBytes)
	}
	m := paylocityPageScript.FindStringSubmatch(page.Text)
	if m == nil {
		return paylocityPageData{}, fail.Shapef("Paylocity board page has no window.pageData")
	}
	var data paylocityPageData
	err = fetch.Decode([]byte(m[1]), &data, "Paylocity window.pageData")
	return data, err
}

// paylocityDetail is one job from its page, with what the list says and the
// page's JSON-LD leaves out; ok is false when it closed meanwhile.
func paylocityDetail(ctx context.Context, h *fetch.Client, company string, listed paylocityListed) (job.Posting, bool, error) {
	id := listed.id()
	pageURL := paylocityOrigin + "/Recruiting/Jobs/Details/" + id
	html, err := h.Text(ctx, pageURL, fetch.Gap(paylocityGap), fetch.Header("Accept", "text/html"))
	if err != nil {
		if fail.Is404(err) {
			return job.Posting{}, false, nil
		}
		return job.Posting{}, false, err
	}
	// A job closed since the list was read lands on the "job not found" page, which has none.
	found := ld.JobPostings(html)
	if len(found) == 0 {
		return job.Posting{}, false, nil
	}
	p, ok := ld.FromJobPosting(found[0], ld.Identity{Source: job.Paylocity, Company: company, Identifier: id, URL: pageURL})
	if !ok {
		return job.Posting{}, false, nil
	}
	p.ApplyURL = paylocityOrigin + "/Recruiting/Jobs/Apply/" + id
	// The list's time is the board's own; the JSON-LD's is the same moment shifted by the UTC offset again.
	if d := strings.TrimSpace(listed.PublishedDate); d != "" {
		p.DatePosted = d
	}
	// "Job Type: Full-time" sits in the page's details, not in its JSON-LD.
	if len(p.EmploymentType) == 0 {
		if m := paylocityJobType.FindStringSubmatch(html); m != nil {
			p.EmploymentType = rules.EmploymentTypeFromLabel(strings.TrimSpace(text.DecodeEntities(m[1])))
		}
	}
	if p.OccupationalCategory == "" {
		p.OccupationalCategory = strings.TrimSpace(listed.HiringDepartment)
	}
	if listed.IsRemote {
		p.WorkplaceType = job.Remote
	}
	return p, true, nil
}
