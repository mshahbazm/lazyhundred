package normalize

import "app/crawl/job"

// Stated is what a job's site last stated for the fields a later check may
// not read (jobs.stated): the listed workplace, pay and place countries,
// never the text or place rules' values, which run again on every save.
type Stated struct {
	WorkplaceType job.WorkplaceType `json:"workplaceType,omitempty"`
	BaseSalary    *job.Salary       `json:"baseSalary,omitempty"`
	// Place countries by label, only for a source that settles its places itself.
	JobLocation []job.Place `json:"jobLocation,omitempty"`
}

// StatedOf is what each listed job's site stated, by identifier, saved as
// jobs.stated. Place countries only when places is true (a source with
// SettlePlaces, the one that marks them unread), from the jobs before the
// place rules, so a kept country is always one the source read; only places
// with one, by label.
func StatedOf(listed []job.Posting, places bool) map[string]Stated {
	out := make(map[string]Stated, len(listed))
	for _, j := range listed {
		s := Stated{WorkplaceType: j.WorkplaceType, BaseSalary: j.BaseSalary}
		if places {
			for _, p := range j.JobLocation {
				if p.AddressLocality != "" && p.AddressCountry != "" {
					s.JobLocation = append(s.JobLocation, job.Place{AddressLocality: p.AddressLocality, AddressCountry: p.AddressCountry})
				}
			}
		}
		out[j.Identifier] = s
	}
	return out
}

// KeepStated puts back, for each job's Unread fields, what its site last
// stated (stored, by identifier), and drops Unread, so the listing hash is
// the job as it stands and a missed read neither clears a field nor rewrites
// the row. JobLocation is kept per place: a place without a country takes the
// one last stated for its label (on this job or another of the board's
// unread ones), so a changed place is never frozen to an old one.
func KeepStated(jobs []job.Posting, stored map[string]Stated) []job.Posting {
	countryOf := map[string]string{}
	for _, s := range stored {
		for _, p := range s.JobLocation {
			if p.AddressLocality != "" && p.AddressCountry != "" {
				if _, seen := countryOf[p.AddressLocality]; !seen {
					countryOf[p.AddressLocality] = p.AddressCountry
				}
			}
		}
	}
	out := make([]job.Posting, len(jobs))
	for i, j := range jobs {
		unread := j.Unread
		j.Unread = nil
		s, held := stored[j.Identifier]
		for _, f := range unread {
			switch f {
			case job.KeepLocation:
				places := make([]job.Place, len(j.JobLocation))
				for k, p := range j.JobLocation {
					if p.AddressCountry == "" && p.AddressLocality != "" {
						p.AddressCountry = countryOf[p.AddressLocality]
					}
					places[k] = p
				}
				j.JobLocation = places
			case job.KeepWorkplace:
				if held && s.WorkplaceType != "" {
					j.WorkplaceType = s.WorkplaceType
				}
			case job.KeepSalary:
				if held && s.BaseSalary != nil {
					j.BaseSalary = s.BaseSalary
				}
			}
		}
		out[i] = j
	}
	return out
}
