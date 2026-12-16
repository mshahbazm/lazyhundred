package audit

// An ATS's own record of one job, read by the audit itself and not through
// our source's mapping: the reference for an ATS whose job pages carry no
// usable markup. One request per job. Each reader takes the fields the ATS
// states plainly (an ISO country code, a workplace label, pay figures) and
// leaves out what it would have to guess, so a field it can't state isn't
// compared. A field counts only where the record states it apart from what
// our mapping reads (Independent): the same field read twice agrees with
// itself and would hide a mapping error, so those fall back to the page's
// markup. SmartRecruiters', Zoho's, Workable's and Greenhouse's records are
// exactly what their mappings read (Greenhouse's list carries the job's
// custom fields, its workplace among them), so they have no reader.
//
// A reader that DecidesOpen also says whether the job is open: its record
// answers 404 once the job is off the ATS's list (Workday: every one of the
// jobs its list had dropped answered 404, or on some tenants 403 S22, which
// sources.WorkdayRecord reads as gone; every listed one its posting,
// 2026-12-09), so the audit asks it instead of reading the board's whole list
// (about 100–150 requests a Workday site).

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/sources"
)

// rawRead is the facts compared, and the raw values they were read from (kept in the result's detail).
type rawRead struct {
	facts  Facts
	fields map[string]string
}

type rawReader struct {
	// read is the job's record; a fail.NotFound when the ATS has no such job.
	read func(ctx context.Context, j SampledJob, h *fetch.Client) (rawRead, error)
	// independent: the fields its record states apart from what our mapping reads: the only ones compared against it.
	independent []Field
	// decidesOpen: its record says open or gone, so the audit asks it instead of the board's list.
	decidesOpen bool
}

var rawReaders = map[job.ATS]*rawReader{
	// Our mapping reads this same record (title, country, remote label): it decides open or gone only.
	job.Workday: {read: workdayRaw, decidesOpen: true},
}

// independentFacts keeps only the fields a reader states independently of our mapping.
func independentFacts(f Facts, r *rawReader) Facts {
	keep := func(x Field) bool { return slices.Contains(r.independent, x) }
	var out Facts
	if keep(FieldTitle) {
		out.Title = f.Title
	}
	if keep(FieldCountry) {
		out.Countries = f.Countries
	}
	if keep(FieldWorkplace) {
		out.Workplace = f.Workplace
	}
	if keep(FieldPay) {
		out.Pay = f.Pay
	}
	return out
}

var workdayJobPath = regexp.MustCompile(`/job/.+$`)

// workdayRaw reads the job's JSON at …/wday/cxs/<tenant>/<site>/job/…: that it
// exists (its remote label and country kept in detail.raw).
func workdayRaw(ctx context.Context, j SampledJob, h *fetch.Client) (rawRead, error) {
	parts := strings.Split(j.Slug, "/")
	u, err := url.Parse(j.URL)
	if err != nil || len(parts) < 3 || parts[0] == "" || parts[2] == "" {
		return rawRead{}, fmt.Errorf("no Workday job path in %s", j.URL)
	}
	path := workdayJobPath.FindString(u.EscapedPath())
	if path == "" {
		return rawRead{}, fmt.Errorf("no Workday job path in %s", j.URL)
	}
	var d struct {
		JobPostingInfo *struct {
			Title                  string `json:"title"`
			RemoteType             string `json:"remoteType"`
			JobRequisitionLocation *struct {
				Country *struct {
					Alpha2Code string `json:"alpha2Code"`
				} `json:"country"`
			} `json:"jobRequisitionLocation"`
		} `json:"jobPostingInfo"`
	}
	origin := u.Scheme + "://" + u.Host
	if err := sources.WorkdayRecord(ctx, h, origin+"/wday/cxs/"+parts[0]+"/"+parts[2]+path, &d); err != nil {
		return rawRead{}, err
	}
	i := d.JobPostingInfo
	// A 200 without the posting isn't a job we can say is open.
	if i == nil || i.Title == "" {
		return rawRead{}, fmt.Errorf("Workday answered without a posting: %s", j.URL)
	}
	country := ""
	if l := i.JobRequisitionLocation; l != nil && l.Country != nil {
		country = l.Country.Alpha2Code
	}
	return rawRead{fields: map[string]string{"remoteType": i.RemoteType, "country": country}}, nil
}
