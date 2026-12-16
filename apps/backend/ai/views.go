package ai

// What of a profile each kind of prompt sees. Built in code, never by a model.
// Each view is its own struct listing what it carries: a field added to
// Profile reaches no prompt until a view names it.

import (
	"fmt"
	"strings"
	"time"
)

// AnonymizedProfile is for judging fit: no name, contact, photo, exact dates
// (duration buckets, so age can't be inferred) or school names (prestige
// bias). Companies stay: they show the domain, not the person.
type AnonymizedProfile struct {
	Headline       string             `json:"headline"`
	Summary        string             `json:"summary"`
	Highlights     []string           `json:"highlights"`
	Industries     []string           `json:"industries"`
	Skills         []Skill            `json:"skills"`
	Experiences    []AnonymizedWork   `json:"experiences"`
	Education      []AnonymizedSchool `json:"education"`
	Certifications []Certification    `json:"certifications"`
	Languages      []Language         `json:"languages"`
}

type AnonymizedWork struct {
	Title        string   `json:"title"`
	Company      string   `json:"company"`
	ContractType string   `json:"contractType,omitempty"`
	Duration     string   `json:"duration"`
	IsCurrent    bool     `json:"isCurrent"`
	Skills       []string `json:"skills"`
	Highlights   []string `json:"highlights"`
}

// AnonymizedSchool has no school and no description: it often names the school.
type AnonymizedSchool struct {
	Degree       string `json:"degree"`
	FieldOfStudy string `json:"fieldOfStudy,omitempty"`
}

func Anonymized(p Profile) AnonymizedProfile {
	now := time.Now()
	work := make([]AnonymizedWork, len(p.Work))
	for i, w := range p.Work {
		work[i] = AnonymizedWork{
			Title: w.Title, Company: w.Company, ContractType: w.ContractType,
			Duration: durationBucket(DurationInMonths(w, now)), IsCurrent: w.IsCurrent,
			Skills: list(w.Skills), Highlights: list(w.Highlights),
		}
	}
	schools := make([]AnonymizedSchool, len(p.Education))
	for i, e := range p.Education {
		schools[i] = AnonymizedSchool{Degree: e.Degree, FieldOfStudy: e.FieldOfStudy}
	}
	certs := make([]Certification, len(p.Certifications))
	for i, c := range p.Certifications {
		// The year dates the person; the name and issuer are the evidence.
		certs[i] = Certification{Name: c.Name, IssuingOrganization: c.IssuingOrganization}
	}
	return AnonymizedProfile{
		Headline: p.Headline, Summary: p.Summary, Highlights: list(p.Highlights), Industries: list(p.Industries),
		Skills: list(p.Skills), Experiences: work, Education: schools, Certifications: certs, Languages: list(p.Languages),
	}
}

// WritingProfile is for writing a CV: the working history with ids to point
// back to. No identity (the CV's header comes from the stored profile).
type WritingProfile struct {
	Headline       string          `json:"headline"`
	Summary        string          `json:"summary"`
	Industries     []string        `json:"industries"`
	Skills         []Skill         `json:"skills"`
	Work           []WritingWork   `json:"work"`
	Education      []Education     `json:"education"`
	Certifications []Certification `json:"certifications"`
	Languages      []Language      `json:"languages"`
}

type WritingWork struct {
	ID           string   `json:"id"`
	Company      string   `json:"company"`
	Title        string   `json:"title"`
	Period       string   `json:"period"`
	Months       *int     `json:"months"`
	ContractType string   `json:"contractType,omitempty"`
	Skills       []string `json:"skills"`
	Highlights   []string `json:"highlights"`
}

func ForWriting(p Profile) WritingProfile {
	now := time.Now()
	work := make([]WritingWork, len(p.Work))
	for i, w := range p.Work {
		work[i] = WritingWork{
			ID: w.ID, Company: w.Company, Title: w.Title, Period: WorkPeriodLabel(w),
			Months: DurationInMonths(w, now), ContractType: w.ContractType,
			Skills: list(w.Skills), Highlights: list(w.Highlights),
		}
	}
	return WritingProfile{
		Headline: p.Headline, Summary: p.Summary, Industries: list(p.Industries), Skills: list(p.Skills),
		Work: work, Education: list(p.Education), Certifications: list(p.Certifications), Languages: list(p.Languages),
	}
}

// ApplyingProfile is for writing application answers and letters: what an
// application can ask, minus what it must never answer from (sex, birth
// date, nationality, pronouns: demographic questions stay with the person)
// and what only costs tokens (the photo, raw source text, app state). The
// saved cover letter is passed on its own as the writing reference.
type ApplyingProfile struct {
	Identity       ApplyingIdentity `json:"identity"`
	Headline       string           `json:"headline"`
	Summary        string           `json:"summary"`
	Highlights     []string         `json:"highlights"`
	Industries     []string         `json:"industries"`
	AboutCandidate string           `json:"aboutCandidate,omitempty"`
	Skills         []Skill          `json:"skills"`
	Work           []Work           `json:"work"`
	Education      []Education      `json:"education"`
	Languages      []Language       `json:"languages"`
	Certifications []Certification  `json:"certifications"`
	Links          Links            `json:"links"`
	Facts          Facts            `json:"facts"`
}

// ApplyingIdentity is Identity without demographics or the photo.
type ApplyingIdentity struct {
	FirstName      string `json:"firstName"`
	LastName       string `json:"lastName"`
	Email          string `json:"email"`
	Phone          string `json:"phone"`
	Location       string `json:"location"`
	City           string `json:"city,omitempty"`
	Country        string `json:"country,omitempty"`
	DrivingLicence string `json:"drivingLicence,omitempty"`
}

func ForApplying(p Profile) ApplyingProfile {
	id := p.Identity
	return ApplyingProfile{
		Identity: ApplyingIdentity{
			FirstName: id.FirstName, LastName: id.LastName, Email: id.Email, Phone: id.Phone,
			Location: id.Location, City: id.City, Country: id.Country, DrivingLicence: id.DrivingLicence,
		},
		Headline: p.Headline, Summary: p.Summary, Highlights: list(p.Highlights), Industries: list(p.Industries),
		AboutCandidate: p.AboutCandidate, Skills: list(p.Skills), Work: list(p.Work), Education: list(p.Education),
		Languages: list(p.Languages), Certifications: list(p.Certifications), Links: p.Links, Facts: p.Facts,
	}
}

// DurationInMonths is how long a job lasted (to now when current or not
// ended), or nil without a start year. Computed in code, never by a model.
func DurationInMonths(w Work, now time.Time) *int {
	if w.StartYear == 0 {
		return nil
	}
	startM := max(w.StartMonth, 1) - 1
	endY, endM := now.Year(), int(now.Month())-1
	if !w.IsCurrent && w.EndYear != 0 {
		endY = w.EndYear
		endM = 11
		if w.EndMonth != 0 {
			endM = w.EndMonth - 1
		}
	}
	months := max(0, (endY-w.StartYear)*12+(endM-startM))
	return &months
}

func durationBucket(months *int) string {
	switch {
	case months == nil:
		return "unknown duration"
	case *months < 12:
		return "<1 year"
	case *months < 24:
		return "1-2 years"
	case *months < 48:
		return "2-4 years"
	case *months < 84:
		return "4-7 years"
	default:
		return "7+ years"
	}
}

var monthNames = [12]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

func ymLabel(year, month int) string {
	if year == 0 {
		return ""
	}
	if month >= 1 && month <= 12 {
		return fmt.Sprintf("%s %d", monthNames[month-1], year)
	}
	return fmt.Sprint(year)
}

// WorkPeriodLabel is "Jan 2020 — Present", "2018 — Mar 2021", …
func WorkPeriodLabel(w Work) string {
	start := ymLabel(w.StartYear, w.StartMonth)
	end := ymLabel(w.EndYear, w.EndMonth)
	if w.IsCurrent || (w.EndYear == 0 && start != "") {
		end = "Present"
	}
	parts := make([]string, 0, 2)
	for _, s := range []string{start, end} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, " — ")
}
