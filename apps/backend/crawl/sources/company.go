package sources

import (
	"context"
	"slices"

	"app/crawl/fetch"
	"app/crawl/job"
	"app/crawl/site"
)

// Company is what a new employer starts with: its website, logo and (from a
// site whose jobs name no one) name. WebsiteJoins false: the website was read
// from the jobs' text, so it only names the board and is no evidence for a join.
type Company struct {
	Website      string
	WebsiteJoins bool
	Logo         string
	Name         string
}

// FindCompany finds a new employer's website, logo and name: from its jobs
// (sameAs, own host), from its site (Profile, one request) for what the jobs
// left out and the site can give, then from its jobs' text. needName: the
// board has no name of its own. A site that fails gives nothing.
func FindCompany(ctx context.Context, h *fetch.Client, s *Source, company string, jobs []job.Posting, needName bool) Company {
	website := site.WebsiteFromJobs(jobs)
	logos := make([]string, len(jobs))
	for i, j := range jobs {
		logos[i] = j.HiringOrganization.Logo
	}
	logo := site.MostCommon(logos)
	var gives []ProfileField
	if s.Profile != nil {
		gives = s.Profile.Gives
	}
	asks := (website == "" && slices.Contains(gives, GivesWebsite)) || (logo == "" && slices.Contains(gives, GivesLogo)) || (needName && slices.Contains(gives, GivesName))
	var ats AtsProfile
	if asks {
		ats = ReadProfile(ctx, h, s, company)
	}
	found := Company{Website: website, WebsiteJoins: true, Logo: logo}
	if needName {
		found.Name = ats.Name
	}
	if found.Website == "" {
		found.Website = ats.Website
	}
	if found.Logo == "" {
		found.Logo = ats.Logo
	}
	if found.Website != "" {
		return found
	}
	name := found.Name
	if name == "" {
		names := make([]string, len(jobs))
		for i, j := range jobs {
			names[i] = j.HiringOrganization.Name
		}
		name = site.MostCommon(names)
	}
	texts := make([]string, len(jobs))
	for i, j := range jobs {
		texts[i] = j.Description
	}
	if w := site.WebsiteFromText(texts, company, name); w != "" {
		found.Website, found.WebsiteJoins = w, false
	}
	return found
}

// ReadProfile is the site's profile of the company, its website as a bare domain; empty when it shows none or fails.
func ReadProfile(ctx context.Context, h *fetch.Client, s *Source, company string) AtsProfile {
	if s.Profile == nil {
		return AtsProfile{}
	}
	if s.PaceByDomain {
		h = h.ByDomain() // a site's subdomains: one pace for the lot, as its crawl
	}
	p, err := s.Profile.Read(ctx, h, company)
	if err != nil {
		return AtsProfile{}
	}
	p.Website = site.WebsiteFrom(p.Website)
	return p
}
