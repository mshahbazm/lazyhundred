package sources

import (
	"net/url"
	"strings"

	"app/crawl/job"
)

// BoardURL formats a public board address from a stored feed without making
// any requests. Keep the stored spelling, even for case-insensitive lookups.
// A malformed or unsupported feed still has an ID but no usable address.
func BoardURL(ats job.ATS, company string) string {
	source, err := For(ats)
	if err != nil || source.Validate(company) != nil {
		return ""
	}
	slug := url.PathEscape(company)
	switch ats {
	case job.Lever:
		host, id := leverBoard(company)
		return "https://" + strings.Replace(host, "api.", "jobs.", 1) + "/" + url.PathEscape(id)
	case job.Greenhouse:
		return "https://job-boards.greenhouse.io/" + slug
	case job.Ashby:
		return "https://jobs.ashbyhq.com/" + slug
	case job.Workable:
		return "https://apply.workable.com/" + slug + "/"
	case job.Manatal:
		return "https://www.careers-page.com/" + slug
	case job.Breezy:
		return breezyBoard(company)
	case job.Recruitee:
		return recruiteeBase(company)
	case job.Teamtailor:
		return "https://" + company + "/jobs"
	case job.SmartRecruiters:
		return "https://careers.smartrecruiters.com/" + slug
	case job.Personio:
		return personioBase(company)
	case job.BambooHR:
		return bamboohrBase(company)
	case job.JazzHR:
		return "https://" + company + ".applytojob.com/apply"
	case job.ZohoRecruit:
		return zohoCareers(company)
	case job.Pinpoint:
		return "https://" + company + ".pinpointhq.com/"
	case job.Gem:
		return gemBoardPage(company)
	case job.Join:
		return joinBoard(company)
	case job.Rippling:
		return ripplingBase + "/" + slug + "/jobs"
	case job.Jobvite:
		return jobviteSite + "/" + slug + "/jobs"
	case job.Oracle:
		origin, site := oracleParts(company)
		return origin + "/hcmUI/CandidateExperience/en/sites/" + url.PathEscape(site)
	case job.Workday:
		parts := workdayPartsOf(company)
		return parts.origin + "/en-US/" + url.PathEscape(parts.site)
	case job.ICIMS:
		return "https://" + company + ".icims.com/jobs/search"
	case job.Paylocity:
		return paylocityOrigin + "/recruiting/jobs/All/" + slug
	case job.UKG:
		board, _ := ukgBoardURL(company)
		return board
	}
	return ""
}
