package sources

// BambooHR: a list without bodies, then one detail request per job; a
// scheduled check fetches the detail only for jobs we don't have yet (FetchNew).
//
//	GET https://{slug}.bamboohr.com/careers/list
//	GET https://{slug}.bamboohr.com/careers/{id}/detail
//
// An unknown company redirects to bamboohr.com's homepage (HTML, not JSON).

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/crawl/fail"
	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
)

const (
	// Every company is a subdomain of the same BambooHR service, one request per job.
	bamboohrGap = 500 * time.Millisecond
	// One detail request per new job: a check fetches at most this many and
	// leaves the rest (new, never stored) for the next turn (More).
	bamboohrMaxDetails = 200
)

// BambooHR's own homepage, where an unknown company's careers list redirects.
var bamboohrHomepage = regexp.MustCompile(`(?i)<link[^>]*rel="canonical"[^>]*href="https://www\.bamboohr\.com/?"`)

var bamboohrWorkplace = map[string]job.WorkplaceType{"0": job.Onsite, "1": job.Remote, "2": job.Hybrid}

var bamboohr = register(&Source{
	ID:  job.BambooHR,
	Gap: bamboohrGap,
	// Each company a subdomain of one backend: paced per domain (fetch.PaceKey), a couple at once.
	PaceByDomain: true,
	MaxInFlight:  2,
	Validate:     text.CheckSlug,
	FetchJobs: func(ctx context.Context, h *fetch.Client, company string) ([]job.Posting, error) {
		r, err := bamboohrFetchNew(ctx, h, company, IDs{}, 0)
		return r.Jobs, err
	},
	FetchNew: bamboohrFetchNew,
	// Its jobs don't name the company (the id is a slug: "sanjel"); its company info does, with its logo.
	// No website anywhere on BambooHR's side.
	Profile: &Profile{
		Gives: []ProfileField{GivesName, GivesLogo},
		Read: func(ctx context.Context, h *fetch.Client, company string) (AtsProfile, error) {
			var info struct {
				Result struct {
					Name    any `json:"name"`
					LogoURL any `json:"logoUrl"`
				} `json:"result"`
			}
			if err := h.JSON(ctx, bamboohrBase(company)+"/company-info", &info, fetch.Gap(bamboohrGap)); err != nil {
				return AtsProfile{}, err
			}
			return AtsProfile{Name: text.Str(info.Result.Name), Logo: text.Str(info.Result.LogoURL)}, nil
		},
	},
})

func bamboohrBase(company string) string {
	return "https://" + url.PathEscape(company) + ".bamboohr.com/careers"
}

type bamboohrLocation struct {
	City           string `json:"city"`
	State          string `json:"state"`
	Province       string `json:"province"`
	Country        string `json:"country"`
	AddressCountry string `json:"addressCountry"`
}

type bamboohrOpening struct {
	JobOpeningShareURL    string            `json:"jobOpeningShareUrl"`
	JobOpeningName        string            `json:"jobOpeningName"`
	DepartmentLabel       string            `json:"departmentLabel"`
	EmploymentStatusLabel string            `json:"employmentStatusLabel"`
	Location              *bamboohrLocation `json:"location"`
	// Filled instead of Location on some jobs.
	AtsLocation *bamboohrLocation `json:"atsLocation"`
	Description string            `json:"description"`
	// Free text: "$16-20/hr, DOE", "CAD $60,000 to $80,000".
	Compensation string `json:"compensation"`
	DatePosted   string `json:"datePosted"`
	IsRemote     bool   `json:"isRemote"`
	// "0", "1", "2"; read loosely in case it comes as a number.
	LocationType any `json:"locationType"`
}

func bamboohrFetchNew(ctx context.Context, h *fetch.Client, company string, known Known, maxDetails int) (NewJobs, error) {
	base := bamboohrBase(company)
	raw, err := h.Text(ctx, base+"/list", fetch.Gap(bamboohrGap))
	if err != nil {
		return NewJobs{}, err
	}
	if !strings.HasPrefix(strings.TrimLeft(raw, " \t\r\n"), "{") {
		// An unknown company redirects to BambooHR's homepage; any other page is an answer we can't read.
		if bamboohrHomepage.MatchString(raw) {
			return NewJobs{}, &fail.NotFound{URL: base + "/list"}
		}
		return NewJobs{}, fail.Shapef("BambooHR careers list is not JSON: %s/list", base)
	}
	var list struct {
		Result json.RawMessage `json:"result"`
	}
	if err := fetch.Decode([]byte(raw), &list, base+"/list"); err != nil {
		return NewJobs{}, err
	}
	rows, err := text.List[struct {
		ID any `json:"id"`
	}](list.Result, "BambooHR list")
	if err != nil {
		return NewJobs{}, err
	}
	var out NewJobs
	var fresh []string
	for _, r := range rows {
		id := bamboohrID(r.ID)
		if known.Has(id) {
			out.Unchanged = append(out.Unchanged, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	take, more := DetailTurn(fresh, bamboohrMaxDetails, maxDetails)
	for _, id := range take {
		var d struct {
			Result struct {
				JobOpening *bamboohrOpening `json:"jobOpening"`
			} `json:"result"`
		}
		if err := h.JSON(ctx, base+"/"+url.PathEscape(id)+"/detail", &d, fetch.Gap(bamboohrGap)); err != nil {
			if fail.Is404(err) {
				continue // closed between the two requests
			}
			return NewJobs{}, err
		}
		if d.Result.JobOpening != nil {
			out.Jobs = append(out.Jobs, mapBambooHR(company, id, *d.Result.JobOpening))
		}
	}
	// The list is one answer, read whole; jobs past the detail budget are new (never stored).
	out.More = more
	return out, nil
}

// bamboohrID is a job id as text, whether the list gives it as a string or a number.
func bamboohrID(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	}
	return ""
}

func bamboohrPlace(l *bamboohrLocation) job.Place {
	if l == nil {
		return job.Place{}
	}
	return job.Place{
		AddressLocality: strings.TrimSpace(l.City),
		AddressRegion:   workdayStr(l.State, l.Province),
		AddressCountry:  workdayStr(l.AddressCountry, l.Country),
	}
}

func mapBambooHR(company, id string, j bamboohrOpening) job.Posting {
	var places []job.Place
	for _, p := range []job.Place{bamboohrPlace(j.Location), bamboohrPlace(j.AtsLocation)} {
		if p != (job.Place{}) {
			places = []job.Place{p}
			break
		}
	}
	out := job.Posting{
		Source:               job.BambooHR,
		Company:              company,
		Identifier:           id,
		Title:                strings.TrimSpace(j.JobOpeningName),
		Description:          text.HTMLToText(j.Description),
		URL:                  workdayStr(j.JobOpeningShareURL, "https://"+company+".bamboohr.com/careers/"+id),
		DatePosted:           strings.TrimSpace(j.DatePosted),
		EmploymentType:       rules.EmploymentTypeFromLabel(j.EmploymentStatusLabel),
		JobLocation:          places,
		OccupationalCategory: strings.TrimSpace(j.DepartmentLabel),
		WorkplaceType:        bamboohrWorkplace[bamboohrID(j.LocationType)],
	}
	if out.WorkplaceType == "" && j.IsRemote {
		out.WorkplaceType = job.Remote
	}
	// The ATS's own pay field, but free text: read with the description rules.
	if j.Compensation != "" {
		country := ""
		if len(places) > 0 {
			country = places[0].AddressCountry
		}
		out.BaseSalary = rules.SalaryFrom(j.Compensation, []string{country})
	}
	return out
}
