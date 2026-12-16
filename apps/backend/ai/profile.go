package ai

import (
	"encoding/json"
	"fmt"
)

// Profile is the person's profile as stored in app.profiles.data (jsonb), with
// only the fields our prompts read. Anything else in the stored document is
// ignored on decode, so it can never reach a model by accident.
type Profile struct {
	Identity       Identity        `json:"identity"`
	Headline       string          `json:"headline"`
	Summary        string          `json:"summary"`
	Highlights     []string        `json:"highlights"`
	Industries     []string        `json:"industries"`
	AboutCandidate string          `json:"aboutCandidate,omitempty"`
	CoverLetter    string          `json:"coverLetter,omitempty"`
	Skills         []Skill         `json:"skills"`
	Work           []Work          `json:"work"`
	Education      []Education     `json:"education"`
	Languages      []Language      `json:"languages"`
	Certifications []Certification `json:"certifications"`
	Links          Links           `json:"links"`
	Facts          Facts           `json:"facts"`
}

// Identity holds who the person is. Demographics (sex, birth date,
// nationality, pronouns) and the photo are read so the type is complete, but
// no view passes them to a model.
type Identity struct {
	FirstName      string `json:"firstName"`
	LastName       string `json:"lastName"`
	Email          string `json:"email"`
	Phone          string `json:"phone"`
	Location       string `json:"location"`
	City           string `json:"city,omitempty"`
	Country        string `json:"country,omitempty"`
	Pronouns       string `json:"pronouns,omitempty"`
	Photo          string `json:"photo,omitempty"`
	DateOfBirth    string `json:"dateOfBirth,omitempty"`
	Nationality    string `json:"nationality,omitempty"`
	Sex            string `json:"sex,omitempty"`
	DrivingLicence string `json:"drivingLicence,omitempty"`
}

// Work is one job the person held. Dates are split integers (month 1-12).
type Work struct {
	ID           string   `json:"id"`
	Company      string   `json:"company"`
	CompanyURL   string   `json:"companyUrl,omitempty"`
	Title        string   `json:"title"`
	Location     string   `json:"location,omitempty"`
	ContractType string   `json:"contractType,omitempty"`
	StartMonth   int      `json:"startMonth,omitzero"`
	StartYear    int      `json:"startYear,omitzero"`
	EndMonth     int      `json:"endMonth,omitzero"`
	EndYear      int      `json:"endYear,omitzero"`
	IsCurrent    bool     `json:"isCurrent"`
	Skills       []string `json:"skills"`
	Highlights   []string `json:"highlights"`
}

type Education struct {
	ID           string `json:"id"`
	School       string `json:"school"`
	Degree       string `json:"degree"`
	FieldOfStudy string `json:"fieldOfStudy,omitempty"`
	GPA          string `json:"gpa,omitempty"`
	Description  string `json:"description,omitempty"`
	StartYear    int    `json:"startYear,omitzero"`
	EndYear      int    `json:"endYear,omitzero"`
	IsCurrent    bool   `json:"isCurrent,omitempty"`
}

type Skill struct {
	Name        string `json:"name"`
	Proficiency string `json:"proficiency,omitempty"`
	Category    string `json:"category,omitempty"`
}

type Language struct {
	LangCode    string     `json:"langCode"`
	Name        string     `json:"name"`
	Proficiency string     `json:"proficiency"`
	CEFR        *CEFRSkill `json:"cefr,omitempty"`
}

type CEFRSkill struct {
	Listening         string `json:"listening"`
	Reading           string `json:"reading"`
	SpokenInteraction string `json:"spokenInteraction"`
	SpokenProduction  string `json:"spokenProduction"`
	Writing           string `json:"writing"`
}

type Certification struct {
	Name                string `json:"name"`
	IssuingOrganization string `json:"issuingOrganization,omitempty"`
	Year                int    `json:"year,omitzero"`
}

type Links struct {
	Website   string `json:"website,omitempty"`
	GitHub    string `json:"github,omitempty"`
	LinkedIn  string `json:"linkedin,omitempty"`
	Portfolio string `json:"portfolio,omitempty"`
	Other     string `json:"other,omitempty"`
}

// Facts are the short answers applications ask for again and again.
type Facts struct {
	SalaryHourly        *float64 `json:"salaryHourly,omitempty"`
	SalaryMonthly       *float64 `json:"salaryMonthly,omitempty"`
	SalaryCurrency      string   `json:"salaryCurrency,omitempty"`
	JobType             string   `json:"jobType,omitempty"`
	NoticeDays          *int     `json:"noticeDays,omitempty"`
	Timezone            string   `json:"timezone,omitempty"`
	EnglishLevel        string   `json:"englishLevel,omitempty"`
	NeedsSponsorship    string   `json:"needsSponsorship,omitempty"`
	AuthorizedCountries string   `json:"authorizedCountries,omitempty"`
	Relocation          string   `json:"relocation,omitempty"`
	HoursOverlap        string   `json:"hoursOverlap,omitempty"`
	YearsOfExperience   string   `json:"yearsOfExperience,omitempty"`
}

// TailoredResume is a CV version for one job. Every work entry points back to
// the profile by SourceID; education is the profile's, by id.
type TailoredResume struct {
	Label        string         `json:"label"`
	Headline     string         `json:"headline"`
	Summary      string         `json:"summary"`
	Highlights   []string       `json:"highlights"`
	Skills       []string       `json:"skills"`
	Work         []TailoredWork `json:"work"`
	EducationIDs []string       `json:"educationIds"`
}

type TailoredWork struct {
	SourceID string   `json:"sourceId"`
	Bullets  []string `json:"bullets"`
}

// DecodeProfile reads a stored profile document. Lists the document leaves
// out come back empty, never nil, so they reach a prompt as [] (not null).
func DecodeProfile(data []byte) (Profile, error) {
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return Profile{}, fmt.Errorf("decode profile: %w", err)
	}
	p.Highlights = list(p.Highlights)
	p.Industries = list(p.Industries)
	p.Skills = list(p.Skills)
	p.Work = list(p.Work)
	p.Education = list(p.Education)
	p.Languages = list(p.Languages)
	p.Certifications = list(p.Certifications)
	for i := range p.Work {
		p.Work[i].Skills = list(p.Work[i].Skills)
		p.Work[i].Highlights = list(p.Work[i].Highlights)
	}
	return p, nil
}

// list turns a nil slice into an empty one, so it encodes as [].
func list[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
