package sources

// Workable: one request lists every open job with its full description; the
// workplace and pay are elsewhere.
//
//	GET  https://apply.workable.com/api/v1/widget/accounts/{slug}?details=true  the jobs, their text and places
//	POST https://apply.workable.com/api/v3/accounts/{slug}/jobs                 10 jobs a page, newest first, with
//	     their workplace; body {"token": nextPage} for the next page
//	GET  https://apply.workable.com/api/v2/accounts/{slug}/jobs/{shortcode}     one job's workplace and salary
//
// Every check maps every job from the widget (one request), so held jobs
// follow its edits; their workplace and pay, read once, are kept as stored
// (Posting.Unread). Every new job is stored on the check that finds it; up to
// workableDetailsPerCheck records a check go to new jobs first (workplace from
// the v3 pages until each was seen, pay from its v2 record), then to a random
// slice of held jobs (v2: workplace and pay), so held values refresh over
// time. Jobs not read keep the widget's values, marked unread.
//
// v2 and v3 have quotas far tighter than the widget's (2026-12-09, one
// address: v2 a few hundred requests at one a second, then about one a
// minute; v3 some hundreds of pages, then Retry-After of ~23 hours; the
// widget answered all along): they are asked without retries (so the client
// never pauses the host for them), and a refusal rests that endpoint for
// workableRest, in this process.
//
// The company id is the slug in apply.workable.com/{slug}.

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	// apply.workable.com is shared by every Workable customer and meters by IP.
	workableGap = time.Second
	// Records read per check (DetailTurn), at one request a second on a shared host.
	workableDetailsPerCheck = 50
	// Of those, at most this many go to held jobs: a check with nothing new
	// stays a few requests on a host every board shares.
	workableRefreshPerCheck = 5
	// v3 pages read per check: the 1,000 newest jobs (a new board's first check; later ones need a page or two).
	workableMaxV3Pages = 100
	// How long an endpoint rests after a refusal (429).
	workableRest = 15 * time.Minute
)

var workableWorkplace = map[string]job.WorkplaceType{"remote": job.Remote, "hybrid": job.Hybrid, "on_site": job.Onsite}

// workableRefused is when each quota-tight endpoint may be asked again, for every check in this process.
var workableRefused struct {
	sync.Mutex
	v2, v3 time.Time
}

func workableResting(v3 bool) bool {
	workableRefused.Lock()
	defer workableRefused.Unlock()
	until := workableRefused.v2
	if v3 {
		until = workableRefused.v3
	}
	return time.Now().Before(until)
}

func workableRestEndpoint(v3 bool) {
	workableRefused.Lock()
	defer workableRefused.Unlock()
	until := time.Now().Add(workableRest)
	if v3 {
		workableRefused.v3 = until
	} else {
		workableRefused.v2 = until
	}
}

var _ = register(&Source{
	ID:           job.Workable,
	GlobalJobIDs: true,
	Gap:          workableGap,
	// One API host for every company: a few at once keep it busy.
	MaxInFlight: 4,
	Validate:    text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		found, err := workableFetchNew(ctx, h, company, IDs{}, 0)
		return found.Jobs, err
	},
	FetchNew: workableFetchNew,
	// The widget alone: the audit needs ids, not records.
	ListIDs: func(ctx context.Context, h *fetch.Client, company string, _ Known) ([]string, bool, error) {
		_, list, err := workableList(ctx, h, company)
		if err != nil {
			return nil, false, err
		}
		ids := make([]string, len(list))
		for i, j := range list {
			ids[i] = j.Shortcode
		}
		return ids, false, nil
	},
	// The account (not the widget) names the company's website, and has its logo.
	Profile: &Profile{
		Gives: []ProfileField{GivesWebsite, GivesLogo},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			var account struct {
				URL  any `json:"url"`
				Logo any `json:"logo"`
			}
			if err := h.JSON(ctx, "https://apply.workable.com/api/v1/accounts/"+url.PathEscape(company), &account, fetch.Gap(workableGap)); err != nil {
				return AtsProfile{}, err
			}
			return AtsProfile{Website: text.Str(account.URL), Logo: text.Str(account.Logo)}, nil
		},
	},
})

type workableLocation struct {
	Country     string `json:"country"`
	CountryCode string `json:"countryCode"`
	Region      string `json:"region"`
	City        string `json:"city"`
	Hidden      bool   `json:"hidden"`
}

type workableJob struct {
	Title          string             `json:"title"`
	Shortcode      string             `json:"shortcode"`
	EmploymentType string             `json:"employment_type"`
	Telecommuting  bool               `json:"telecommuting"`
	Department     string             `json:"department"`
	Industry       string             `json:"industry"`
	URL            string             `json:"url"`
	ApplicationURL string             `json:"application_url"`
	PublishedOn    string             `json:"published_on"`
	Description    string             `json:"description"`
	Locations      []workableLocation `json:"locations"`
}

// workableV3Job is one job of a v3 page: its workplace is what we read it for.
type workableV3Job struct {
	Shortcode any `json:"shortcode"`
	Workplace any `json:"workplace"`
}

// workableRecord is a v2 record's workplace and salary (the widget has neither).
type workableRecord struct {
	Workplace       any `json:"workplace"`
	SalaryFrom      any `json:"salary_from"`
	SalaryTo        any `json:"salary_to"`
	SalaryCurrency  any `json:"salary_currency_iso_code"`
	SalaryFrequency any `json:"salary_frequency"`
}

// workableList is the widget's account name and its jobs, one entry per job.
func workableList(ctx context.Context, h *fetch.Client, company string) (string, []workableJob, error) {
	var data struct {
		Name any             `json:"name"`
		Jobs json.RawMessage `json:"jobs"`
	}
	u := "https://apply.workable.com/api/v1/widget/accounts/" + url.PathEscape(company) + "?details=true"
	if err := h.JSON(ctx, u, &data, fetch.Gap(workableGap)); err != nil {
		return "", nil, err
	}
	entries, err := text.List[workableJob](data.Jobs, "Workable jobs")
	if err != nil {
		return "", nil, err
	}
	return text.Str(data.Name), workableByJob(entries), nil
}

func workableFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, _ int) (NewJobs, error) {
	name, list, err := workableList(ctx, h, company)
	if err != nil {
		return NewJobs{}, err
	}
	// Up to workableDetailsPerCheck records a check: new jobs first, then a
	// random slice of the held ones, so their workplace and pay (a pay
	// removed, a workplace changed) refresh over time. Every job is stored now
	// all the same. (maxDetails is not applied: every job is stored from the
	// widget either way, the records only add workplace and pay.)
	var fresh, held []workableJob
	for _, j := range list {
		if known.Has(j.Shortcode) {
			held = append(held, j)
		} else {
			fresh = append(fresh, j)
		}
	}
	fresh, _ = DetailTurn(fresh, workableDetailsPerCheck, 0)
	refresh, _ := DetailTurn(held, min(workableRefreshPerCheck, workableDetailsPerCheck-len(fresh)), 0)

	// v3 for the new jobs' workplace (newest first: a page or two); each v2 record states workplace and pay.
	workplaces := map[string]string{}
	if len(fresh) > 0 {
		wanted := make(map[string]bool, len(fresh))
		for _, j := range fresh {
			wanted[j.Shortcode] = true
		}
		if workplaces, err = workableWorkplaces(ctx, h, company, wanted); err != nil {
			return NewJobs{}, err
		}
	}
	records, err := workableRecords(ctx, h, company, append(fresh, refresh...))
	if err != nil {
		return NewJobs{}, err
	}

	jobs := make([]job.Posting, len(list))
	for i, j := range list {
		record, read := records[j.Shortcode]
		// v3's workplace, else the record's (v3 states none for some jobs).
		workplace, seen := workplaces[j.Shortcode]
		if workplace == "" && read {
			workplace = text.Str(record.Workplace)
		}
		var r *workableRecord
		if read {
			r = &record
		}
		p := j.posting(company, name, workplace, r)
		// What this check didn't read (a job we hold, one past the budget, an
		// endpoint resting) keeps what its site stated last.
		if !seen && !read {
			p.Unread = append(p.Unread, job.KeepWorkplace)
		}
		if !read {
			p.Unread = append(p.Unread, job.KeepSalary)
		}
		jobs[i] = p
	}
	return NewJobs{Jobs: jobs}, nil
}

// workableWorkplaces is the workplace of each wanted job seen in the v3 list
// ("": it states none), newest first, until every one was seen (up to
// workableMaxV3Pages). A page that fails ends it with what was read (a
// refusal also rests the endpoint): the jobs come from the widget, and keep
// its telecommuting. Only a stop of the whole check is an error.
func workableWorkplaces(ctx context.Context, h *fetch.Client, company string, wanted map[string]bool) (map[string]string, error) {
	found := map[string]string{}
	left := len(wanted)
	token := ""
	u := "https://apply.workable.com/api/v3/accounts/" + url.PathEscape(company) + "/jobs"
	for page := 0; left > 0 && page < workableMaxV3Pages && !workableResting(true); page++ {
		body := map[string]string{}
		if token != "" {
			body["token"] = token
		}
		var d struct {
			Results  json.RawMessage `json:"results"`
			NextPage any             `json:"nextPage"`
		}
		err := h.JSON(ctx, u, &d, fetch.PostJSON(body), fetch.Gap(workableGap), fetch.Retries(0))
		var results []workableV3Job
		if err == nil {
			results, err = text.List[workableV3Job](d.Results, "Workable v3 jobs")
		}
		if err != nil {
			if fail.Stopped(err) {
				return nil, err
			}
			if fail.Status(err) == 429 {
				workableRestEndpoint(true)
			}
			break
		}
		for _, r := range results {
			sc, _ := r.Shortcode.(string)
			if sc == "" || !wanted[sc] {
				continue
			}
			if _, dup := found[sc]; !dup {
				left--
			}
			found[sc] = text.Str(r.Workplace)
		}
		if token = text.Str(d.NextPage); token == "" {
			break
		}
	}
	return found, nil
}

// workableRecords are the v2 records of these jobs that answered, by
// shortcode. A refusal (429) ends the reads and rests the endpoint; the jobs
// not asked keep their stored pay (crawl:refetch --missing pay asks later).
func workableRecords(ctx context.Context, h *fetch.Client, company string, take []workableJob) (map[string]workableRecord, error) {
	got := map[string]workableRecord{}
	for _, j := range take {
		if workableResting(false) {
			break
		}
		var r workableRecord
		u := "https://apply.workable.com/api/v2/accounts/" + url.PathEscape(company) + "/jobs/" + url.PathEscape(j.Shortcode)
		err := h.JSON(ctx, u, &r, fetch.Gap(workableGap), fetch.Retries(0))
		if err == nil {
			got[j.Shortcode] = r
			continue
		}
		if fail.Stopped(err) {
			return nil, err
		}
		if fail.Status(err) == 429 {
			workableRestEndpoint(false)
			break
		}
		// 404 (closed since the list) or any other failure: not read, so the job keeps its stored pay.
	}
	return got, nil
}

// workableByJob makes one entry per job: the widget lists a job once per
// place (pavago: 2,622 entries, 993 jobs), each with that place alone.
func workableByJob(entries []workableJob) []workableJob {
	at := map[string]int{}
	var out []workableJob
	for _, e := range entries {
		if i, seen := at[e.Shortcode]; seen {
			out[i].Locations = append(out[i].Locations, e.Locations...)
			continue
		}
		at[e.Shortcode] = len(out)
		e.Locations = append([]workableLocation(nil), e.Locations...)
		out = append(out, e)
	}
	return out
}

func (j workableJob) posting(company, name, workplace string, r *workableRecord) job.Posting {
	p := job.Posting{
		Source:               job.Workable,
		Company:              company,
		Identifier:           j.Shortcode,
		Title:                strings.TrimSpace(j.Title),
		Description:          text.HTMLToText(j.Description),
		URL:                  j.URL,
		ApplyURL:             strings.TrimSpace(j.ApplicationURL),
		DatePosted:           strings.TrimSpace(j.PublishedOn),
		HiringOrganization:   job.Organization{Name: name},
		EmploymentType:       rules.EmploymentTypeFromLabel(j.EmploymentType),
		OccupationalCategory: strings.TrimSpace(j.Department),
		Industry:             strings.TrimSpace(j.Industry),
		// v3's workplace; without one, the widget's telecommuting (its false says nothing: left to the text).
		WorkplaceType: workableWorkplace[workplace],
	}
	if p.WorkplaceType == "" && j.Telecommuting {
		p.WorkplaceType = job.Remote
	}
	for _, l := range j.Locations {
		if l.Hidden {
			continue
		}
		p.JobLocation = append(p.JobLocation, job.Place{
			AddressLocality: strings.TrimSpace(l.City),
			AddressRegion:   strings.TrimSpace(l.Region),
			AddressCountry:  firstOf(strings.TrimSpace(l.CountryCode), strings.TrimSpace(l.Country)),
		})
	}
	if r != nil {
		p.BaseSalary = workableSalary(*r)
	}
	return p
}

// workableSalary is the record's salary as written (its unit through
// rules.UnitOf); normalize puts it in our one form.
func workableSalary(r workableRecord) *job.Salary {
	return (&job.Salary{
		MinValue: text.Num(r.SalaryFrom),
		MaxValue: text.Num(r.SalaryTo),
		Currency: text.Str(r.SalaryCurrency),
		UnitText: rules.UnitOf(text.Str(r.SalaryFrequency)),
	}).Clean()
}
