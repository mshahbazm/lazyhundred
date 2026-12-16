// Package profile is the person's profile (app.profiles.data): the one record
// every client reads and writes, and what CVs and answers are made from. The
// same shape as Profile in packages/shared/src/profile.ts; keep them in step
// until the extension reads its types from here.
package profile

// Profile is everything we know about the person, in their own words.
type Profile struct {
	Identity       Identity          `json:"identity"`
	Headline       string            `json:"headline"`
	Summary        string            `json:"summary"`
	Highlights     []string          `json:"highlights"`
	Industries     []string          `json:"industries"`
	AboutCandidate string            `json:"aboutCandidate,omitzero"`
	CoverLetter    string            `json:"coverLetter,omitzero"`
	Skills         []Skill           `json:"skills"`
	Work           []Work            `json:"work"`
	Education      []Education       `json:"education"`
	Languages      []Language        `json:"languages"`
	Certifications []Certification   `json:"certifications"`
	Links          Links             `json:"links"`
	Facts          Facts             `json:"facts"`
	Europass       *Europass         `json:"europass,omitzero"`
	Sources        map[string]Source `json:"sources,omitzero"`
	JobSearch      *JobSearch        `json:"jobSearch,omitzero"`
	Onboarding     *Onboarding       `json:"onboarding,omitzero"`
}

// Identity is who the person is and how to reach them.
type Identity struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	// Location is free text, like "Lahore, Pakistan".
	Location string `json:"location"`
	City     string `json:"city,omitzero"`
	// Country is ISO 3166-1 alpha-2 where known.
	Country  string `json:"country,omitzero"`
	Pronouns string `json:"pronouns,omitzero"`
	// Photo is a data: URL (JPEG/PNG).
	Photo          string `json:"photo,omitzero"`
	DateOfBirth    string `json:"dateOfBirth,omitzero"`
	Nationality    string `json:"nationality,omitzero"`
	Sex            string `json:"sex,omitzero"`
	DrivingLicence string `json:"drivingLicence,omitzero"`
}

// Skill is one skill, optionally rated.
type Skill struct {
	Name string `json:"name"`
	// Proficiency is basic, intermediate, advanced or expert.
	Proficiency string `json:"proficiency,omitzero"`
	// Category is primary or secondary.
	Category string `json:"category,omitzero"`
}

// Work is one job the person held.
type Work struct {
	ID         string `json:"id"`
	Company    string `json:"company"`
	CompanyURL string `json:"companyUrl,omitzero"`
	Title      string `json:"title"`
	Location   string `json:"location,omitzero"`
	// ContractType is full_time, part_time, contract, freelance, internship or temporary.
	ContractType string   `json:"contractType,omitzero"`
	StartMonth   int      `json:"startMonth,omitzero"`
	StartYear    int      `json:"startYear,omitzero"`
	EndMonth     int      `json:"endMonth,omitzero"`
	EndYear      int      `json:"endYear,omitzero"`
	IsCurrent    bool     `json:"isCurrent"`
	Skills       []string `json:"skills"`
	Highlights   []string `json:"highlights"`
}

// Education is one school, degree or course.
type Education struct {
	ID           string `json:"id"`
	School       string `json:"school"`
	Degree       string `json:"degree"`
	FieldOfStudy string `json:"fieldOfStudy,omitzero"`
	GPA          string `json:"gpa,omitzero"`
	Description  string `json:"description,omitzero"`
	StartYear    int    `json:"startYear,omitzero"`
	EndYear      int    `json:"endYear,omitzero"`
	IsCurrent    bool   `json:"isCurrent,omitzero"`
}

// Language is a language the person speaks.
type Language struct {
	// LangCode is the 2-letter ISO 639-1 code.
	LangCode string `json:"langCode"`
	Name     string `json:"name"`
	// Proficiency is elementary, limited_working, professional_working,
	// full_professional or native_bilingual.
	Proficiency string `json:"proficiency"`
	CEFR        *CEFR  `json:"cefr,omitzero"`
}

// CEFR rates each language skill A1–C2 (Europass).
type CEFR struct {
	Listening         string `json:"listening"`
	Reading           string `json:"reading"`
	SpokenInteraction string `json:"spokenInteraction"`
	SpokenProduction  string `json:"spokenProduction"`
	Writing           string `json:"writing"`
}

// Certification is one certificate.
type Certification struct {
	Name                string `json:"name"`
	IssuingOrganization string `json:"issuingOrganization,omitzero"`
	Year                int    `json:"year,omitzero"`
}

// Links are the person's own pages.
type Links struct {
	Website   string `json:"website,omitzero"`
	GitHub    string `json:"github,omitzero"`
	LinkedIn  string `json:"linkedin,omitzero"`
	Portfolio string `json:"portfolio,omitzero"`
	Other     string `json:"other,omitzero"`
}

// Facts are the short answers application forms keep asking.
type Facts struct {
	SalaryHourly  *float64 `json:"salaryHourly,omitzero"`
	SalaryMonthly *float64 `json:"salaryMonthly,omitzero"`
	// SalaryCurrency is the ISO 4217 code both rates are in.
	SalaryCurrency string `json:"salaryCurrency,omitzero"`
	// JobType is the kinds of contract they're after, comma-joined: "full_time, contract".
	JobType string `json:"jobType,omitzero"`
	// NoticeDays is days until they can start; 0 = immediately.
	NoticeDays          *int   `json:"noticeDays,omitzero"`
	Timezone            string `json:"timezone,omitzero"`
	EnglishLevel        string `json:"englishLevel,omitzero"`
	NeedsSponsorship    string `json:"needsSponsorship,omitzero"`
	AuthorizedCountries string `json:"authorizedCountries,omitzero"`
	Relocation          string `json:"relocation,omitzero"`
	HoursOverlap        string `json:"hoursOverlap,omitzero"`
	YearsOfExperience   string `json:"yearsOfExperience,omitzero"`
}

// Europass holds the sections only the Europass CV format has.
type Europass struct {
	CommunicationSkills   []string        `json:"communicationSkills,omitzero"`
	OrganisationalSkills  []string        `json:"organisationalSkills,omitzero"`
	DigitalSkills         *DigitalSkills  `json:"digitalSkills,omitzero"`
	AdditionalInformation []LabeledString `json:"additionalInformation,omitzero"`
}

// DigitalSkills are Europass's self-assessed digital skills.
type DigitalSkills struct {
	InformationProcessing string `json:"informationProcessing,omitzero"`
	Communication         string `json:"communication,omitzero"`
	ContentCreation       string `json:"contentCreation,omitzero"`
	Safety                string `json:"safety,omitzero"`
	ProblemSolving        string `json:"problemSolving,omitzero"`
	Note                  string `json:"note,omitzero"`
}

// LabeledString is a label and its value.
type LabeledString struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Source is a text the profile was learned from, and when (unix ms).
type Source struct {
	Text string `json:"text"`
	At   int64  `json:"at"`
}

// JobSearch is what work the person wants and where.
type JobSearch struct {
	// Categories are work kinds: sales, marketing, support, finance, admin, tech, engineering.
	Categories []string `json:"categories"`
	// Role is "something else": a role in their own words, searched as keywords.
	Role string `json:"role,omitzero"`
	// Country is ISO 3166-1 alpha-2.
	Country string `json:"country,omitzero"`
}

// Onboarding is where the person is in the first run.
type Onboarding struct {
	Resume *struct {
		Wanted *bool `json:"wanted,omitzero"`
	} `json:"resume,omitzero"`
	// Intent is hired or found.
	Intent     string `json:"intent,omitzero"`
	Profession string `json:"profession,omitzero"`
}
