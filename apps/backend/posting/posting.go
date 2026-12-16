// Package posting is the job posting's vocabulary: schema.org JobPosting names,
// flattened, plus the fields that are ours (workplace type, category,
// seniority, visa sponsorship). The crawler maps every ATS onto these; the
// API, the dashboard and the data API read them. Unknown is the zero value
// (nil or ""), never a guess.
package posting

// ATS is a job site we read boards from (crawl.feeds.source).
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

// ATSs lists every ATS we read, in the order the crawler registers them.
var ATSs = []ATS{
	Workable, Manatal, Lever, Greenhouse, Ashby, Breezy, Recruitee, Teamtailor,
	SmartRecruiters, Personio, BambooHR, JazzHR, ZohoRecruit, Workday, Pinpoint,
	Gem, ICIMS, Join, Oracle, Rippling, Paylocity, UKG, Jobvite,
}

// CasedIDs are the ATSs whose company ids keep their letter case (Workday's
// and Oracle's site names); every other ATS reads ids caselessly.
var CasedIDs = []ATS{Workday, Oracle}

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

// SalaryUnit is a schema.org unitText for pay.
type SalaryUnit string

const (
	Hour  SalaryUnit = "HOUR"
	Day   SalaryUnit = "DAY"
	Week  SalaryUnit = "WEEK"
	Month SalaryUnit = "MONTH"
	Year  SalaryUnit = "YEAR"
)

// Salary is schema.org baseSalary, flattened. Currency is ISO 4217.
type Salary struct {
	Currency string     `json:"currency,omitzero"`
	MinValue *float64   `json:"minValue,omitzero"`
	MaxValue *float64   `json:"maxValue,omitzero"`
	UnitText SalaryUnit `json:"unitText,omitzero"`
}

// Place is schema.org Place / PostalAddress, flattened. AddressCountry is an
// ISO 3166-1 alpha-2 code only; other text lives in the region or locality.
type Place struct {
	AddressLocality string `json:"addressLocality,omitzero"`
	AddressRegion   string `json:"addressRegion,omitzero"`
	AddressCountry  string `json:"addressCountry,omitzero"`
}

// WorkplaceType is ours: schema.org only knows "remote or not".
type WorkplaceType string

const (
	Remote WorkplaceType = "REMOTE"
	Hybrid WorkplaceType = "HYBRID"
	Onsite WorkplaceType = "ONSITE"
)

// Category is the job's role family: the buttons on the listing page.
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

// VisaSponsorship is whether the employer will sponsor a work visa, as the
// posting says.
type VisaSponsorship string

const (
	SponsorsVisa      VisaSponsorship = "yes"
	DoesntSponsorVisa VisaSponsorship = "no"
)

// EducationLevel is the least schooling the posting requires.
type EducationLevel string

const (
	HighSchool EducationLevel = "high_school"
	Bachelor   EducationLevel = "bachelor"
	Master     EducationLevel = "master"
	Doctorate  EducationLevel = "doctorate"
)

// Regions are the region tokens an applicant location may hold besides ISO
// country codes.
var Regions = []string{"WORLDWIDE", "LATAM", "EUROPE", "EMEA", "APAC", "AFRICA", "MENA", "NORTH_AMERICA"}

// Status is a job's lifecycle: open while its board lists it, closed after
// it went missing (and deleted 30 days later, unless someone saved it).
type Status string

const (
	Open   Status = "open"
	Closed Status = "closed"
)

// Stated is what the ATS itself said about the fields a check may not read
// (app.jobs.stated), kept so a text guess never freezes over them.
type Stated struct {
	WorkplaceType WorkplaceType `json:"workplaceType,omitzero"`
	BaseSalary    *Salary       `json:"baseSalary,omitzero"`
	JobLocation   []Place       `json:"jobLocation,omitzero"`
}
