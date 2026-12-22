// Package job is the one shape every job site's reader turns its jobs into.
//
// Field names follow schema.org JobPosting (what Google for Jobs reads), so
// our data maps 1:1 onto it and onto most job sites. The shape is flatter than
// schema.org (no @type wrappers), and a few fields are ours where the standard
// has a gap: WorkplaceType (schema.org only knows "remote or not"), Category,
// Seniority, VisaSponsorship. Unknown is always the zero value, never a guess.
//
// The JSON names are the stored ones (jobs.stated, the listing hash), so a job
// marshals the same as the TypeScript crawler's did.
package job

// ATS names one job site (applicant tracking system) we read.
type ATS string

const (
	Workable        ATS = "workable"
	Manatal         ATS = "manatal"
	Lever           ATS = "lever"
	Greenhouse      ATS = "greenhouse"
	Ashby           ATS = "ashby"
	Breezy          ATS = "breezy"
	Recruitee       ATS = "recruitee"
	Teamtailor      ATS = "teamtailor"
	SmartRecruiters ATS = "smartrecruiters"
	Personio        ATS = "personio"
	BambooHR        ATS = "bamboohr"
	JazzHR          ATS = "jazzhr"
	ZohoRecruit     ATS = "zohorecruit"
	Workday         ATS = "workday"
	Pinpoint        ATS = "pinpoint"
	Gem             ATS = "gem"
	ICIMS           ATS = "icims"
	Join            ATS = "join"
	Oracle          ATS = "oracle"
	Rippling        ATS = "rippling"
	Paylocity       ATS = "paylocity"
	UKG             ATS = "ukg"
	Jobvite         ATS = "jobvite"
)

// AllATS lists every job site we read, in the crawler's order.
var AllATS = []ATS{
	Workable, Manatal, Lever, Greenhouse, Ashby, Breezy, Recruitee, Teamtailor,
	SmartRecruiters, Personio, BambooHR, JazzHR, ZohoRecruit, Workday, Pinpoint,
	Gem, ICIMS, Join, Oracle, Rippling, Paylocity, UKG, Jobvite,
}

// Disabled is a source we keep the companies of but no longer read or add boards for
// (its boards are 'paused'). To bring one back: take it out here and set its boards active.
func Disabled(a ATS) bool {
	switch a {
	case Workday, ICIMS, UKG, Paylocity:
		return true
	case Rippling:
		// Its whole job site answers our crawler with a Cloudflare challenge
		// (since 2026-12-18). Off until Rippling lets us read it.
		return true
	}
	return false
}

// DisabledSources lists the sources Disabled names, as the database spells them.
func DisabledSources() []string {
	var out []string
	for _, a := range AllATS {
		if Disabled(a) {
			out = append(out, string(a))
		}
	}
	return out
}

// EmploymentType is a schema.org employmentType value.
type EmploymentType string

const (
	FullTime   EmploymentType = "FULL_TIME"
	PartTime   EmploymentType = "PART_TIME"
	Contractor EmploymentType = "CONTRACTOR"
	Temporary  EmploymentType = "TEMPORARY"
	Intern     EmploymentType = "INTERN"
	PerDiem    EmploymentType = "PER_DIEM"
	Volunteer  EmploymentType = "VOLUNTEER"
	OtherType  EmploymentType = "OTHER"
)

// SalaryUnit is a schema.org unitText value for pay.
type SalaryUnit string

const (
	Hour  SalaryUnit = "HOUR"
	Day   SalaryUnit = "DAY"
	Week  SalaryUnit = "WEEK"
	Month SalaryUnit = "MONTH"
	Year  SalaryUnit = "YEAR"
)

// SalaryUnits are the units, shortest first.
var SalaryUnits = []SalaryUnit{Hour, Day, Week, Month, Year}

// Salary is schema.org baseSalary (MonetaryAmount + QuantitativeValue), flattened.
// A zero figure is unknown (pay is never 0).
type Salary struct {
	// ISO 4217, e.g. USD (rules.CleanSalary).
	Currency string     `json:"currency,omitempty"`
	MinValue float64    `json:"minValue,omitempty"`
	MaxValue float64    `json:"maxValue,omitempty"`
	UnitText SalaryUnit `json:"unitText,omitempty"`
}

// Place is schema.org Place / PostalAddress, flattened.
type Place struct {
	AddressLocality string `json:"addressLocality,omitempty"`
	AddressRegion   string `json:"addressRegion,omitempty"`
	// ISO 3166-1 alpha-2 only (normalize: other text moves to the region or locality).
	AddressCountry string `json:"addressCountry,omitempty"`
}

// WorkplaceType is ours: schema.org's jobLocationType only has TELECOMMUTE. REMOTE maps to it.
type WorkplaceType string

const (
	Remote WorkplaceType = "REMOTE"
	Hybrid WorkplaceType = "HYBRID"
	Onsite WorkplaceType = "ONSITE"
)

// Category is ours: the buttons on the listing page.
type Category string

const (
	Sales       Category = "sales"
	Marketing   Category = "marketing"
	Support     Category = "support"
	Finance     Category = "finance"
	Admin       Category = "admin"
	Design      Category = "design"
	Tech        Category = "tech"
	Engineering Category = "engineering"
	Other       Category = "other"
)

// Seniority is ours: schema.org only has months of experience.
type Seniority string

const (
	InternLevel Seniority = "intern"
	Entry       Seniority = "entry"
	Mid         Seniority = "mid"
	Senior      Seniority = "senior"
	Lead        Seniority = "lead"
	Executive   Seniority = "executive"
)

// VisaSponsorship is ours: whether the employer sponsors a work visa, as the posting says.
type VisaSponsorship string

const (
	VisaYes VisaSponsorship = "yes"
	VisaNo  VisaSponsorship = "no"
)

// EducationLevel is the least schooling a posting requires (schema.org educationRequirements, as a level).
type EducationLevel string

const (
	HighSchool EducationLevel = "high_school"
	Bachelor   EducationLevel = "bachelor"
	Master     EducationLevel = "master"
	Doctorate  EducationLevel = "doctorate"
)

// Region tokens an applicant location can be, besides ISO country codes.
const (
	Worldwide    = "WORLDWIDE"
	LATAM        = "LATAM"
	Europe       = "EUROPE"
	EMEA         = "EMEA"
	APAC         = "APAC"
	Africa       = "AFRICA"
	MENA         = "MENA"
	NorthAmerica = "NORTH_AMERICA"
)

// Regions in the order the place rules name them.
var Regions = []string{Worldwide, LATAM, Europe, EMEA, APAC, Africa, MENA, NorthAmerica}

// KeptField is a field a source reads apart from its list, which one check may
// not have read. JobLocation: the countries a source's SettlePlaces read for
// its places (Personio's office addresses, on job pages), kept per place label.
type KeptField string

const (
	KeepWorkplace KeptField = "workplaceType"
	KeepSalary    KeptField = "baseSalary"
	KeepLocation  KeptField = "jobLocation"
)

// Organization is the hiring organization as a posting names it.
type Organization struct {
	Name   string `json:"name,omitempty"`
	SameAs string `json:"sameAs,omitempty"`
	Logo   string `json:"logo,omitempty"`
}

// Posting is one job as its site lists it, in schema.org JobPosting's names.
type Posting struct {
	// Fields this read didn't see (a feed that failed, a record not asked for
	// a job we hold): the stored value stands, so a missed read never clears
	// or rewrites a job. Never part of the listing hash.
	Unread []KeptField `json:"unread,omitempty"`

	// Identity: (Source, Company, Identifier) is unique.
	Source ATS `json:"source"`
	// The company's id on that site (the slug or host in its URL).
	Company string `json:"company"`
	// The site's own id for the job.
	Identifier string `json:"identifier"`

	Title string `json:"title"`
	// Plain text that keeps its structure: paragraphs, "## " headings, "- " bullets.
	Description string `json:"description"`
	// The page a person reads the job on.
	URL string `json:"url"`
	// Where the application form is, when the site has a separate one.
	ApplyURL string `json:"applyUrl,omitempty"`
	// ISO date or date-time.
	DatePosted         string           `json:"datePosted,omitempty"`
	ValidThrough       string           `json:"validThrough,omitempty"`
	HiringOrganization Organization     `json:"hiringOrganization"`
	EmploymentType     []EmploymentType `json:"employmentType,omitempty"`
	BaseSalary         *Salary          `json:"baseSalary,omitempty"`
	JobLocation        []Place          `json:"jobLocation"`
	// Who may apply from where (schema.org applicantLocationRequirements): ISO codes or region tokens.
	ApplicantLocationRequirements []string `json:"applicantLocationRequirements,omitempty"`
	WorkHours                     string   `json:"workHours,omitempty"`
	// The site's own department / team label, as written.
	OccupationalCategory string `json:"occupationalCategory,omitempty"`
	Industry             string `json:"industry,omitempty"`

	WorkplaceType   WorkplaceType   `json:"workplaceType,omitempty"`
	Category        Category        `json:"category,omitempty"`
	Seniority       Seniority       `json:"seniority,omitempty"`
	Language        string          `json:"language,omitempty"` // ISO 639-1 of the posting's text
	VisaSponsorship VisaSponsorship `json:"visaSponsorship,omitempty"`
	// The fewest years of experience asked for, 0–20 (nil: unknown).
	ExperienceYears *int           `json:"experienceYears,omitempty"`
	EducationLevel  EducationLevel `json:"educationLevel,omitempty"`
	// Tools, standards, licences and practices the job asks for, by their names
	// in the rules' skill list, in the order the posting names them.
	Skills []string `json:"skills,omitempty"`
	// Spoken languages the job requires, and the ones nice to have (ISO 639-1),
	// in the order the posting names them. Never the same language in both.
	RequiredLanguages  []string `json:"requiredLanguages,omitempty"`
	PreferredLanguages []string `json:"preferredLanguages,omitempty"`
}

// Countries are the place countries the posting names, in order ("" for a place without one).
func (p *Posting) Countries() []string {
	out := make([]string, len(p.JobLocation))
	for i, pl := range p.JobLocation {
		out[i] = pl.AddressCountry
	}
	return out
}

// Clean drops an empty salary, so a source can build one field by field.
func (s *Salary) Clean() *Salary {
	if s == nil || (s.MinValue == 0 && s.MaxValue == 0) {
		return nil
	}
	return s
}
