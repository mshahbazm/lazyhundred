// Package company is the vocabulary of employers (app.employers): what kind
// of company, its industry and size, and what the enricher reads off its
// homepage.
package company

// Kind says how a company hires. Set by a migration, never by the crawler's
// or the model's rules.
type Kind string

const (
	// Direct hires for itself.
	Direct Kind = "direct"
	// Agency recruits for clients.
	Agency Kind = "agency"
	// Staffing employs people and places them with clients.
	Staffing Kind = "staffing"
	// Marketplace is an AI-training talent marketplace: gig work, hidden from
	// job seekers by default.
	Marketplace Kind = "marketplace"
	Unknown     Kind = "unknown"
)

// Industry is what a company does ("other" is stored but shown as unknown).
type Industry string

// Industries lists every industry, in the order the classifier sees them.
var Industries = []Industry{
	"software", "it_services", "cybersecurity", "ai_data", "hardware_semiconductors",
	"telecommunications", "internet_marketplaces", "fintech", "banking", "insurance",
	"investment_management", "crypto_blockchain", "ecommerce", "retail", "consumer_goods",
	"food_beverage", "hospitality_travel", "healthcare_services", "biotech_pharma",
	"medical_devices", "health_tech", "education", "government_public_sector", "nonprofit",
	"media_entertainment", "gaming", "marketing_advertising", "staffing_recruiting",
	"outsourcing_bpo", "consulting", "legal", "accounting", "real_estate", "construction",
	"manufacturing", "automotive", "aerospace_defense", "energy_utilities",
	"climate_cleantech", "logistics_transportation", "agriculture", "chemicals_materials",
	"other",
}

// Size is a headcount band.
type Size string

// Sizes lists the bands, smallest first.
var Sizes = []Size{"1-10", "11-50", "51-200", "201-500", "501-1000", "1001-5000", "5001-10000", "10001+"}

// SizeSource says where a size came from: the company's own words, or
// worked out from how many jobs it has open.
type SizeSource string

const (
	SizeStated    SizeSource = "stated"
	SizeEstimated SizeSource = "estimated"
)

// LogoSource is where logo_url came from: the ATS's wins, the site's icon
// is the last resort.
type LogoSource string

const (
	LogoFromATS      LogoSource = "ats"
	LogoFromHomepage LogoSource = "homepage"
	LogoFromFavicon  LogoSource = "favicon"
)

// Links are the company's own profiles elsewhere, as its homepage links them,
// keyed by site: linkedin, x, facebook, instagram, youtube, tiktok, github,
// glassdoor, crunchbase.
type Links map[string]string

// Address is a stated postal address (schema.org PostalAddress, flattened).
// AddressCountry is ISO alpha-2.
type Address struct {
	StreetAddress   string `json:"streetAddress,omitzero"`
	AddressLocality string `json:"addressLocality,omitzero"`
	AddressRegion   string `json:"addressRegion,omitzero"`
	PostalCode      string `json:"postalCode,omitzero"`
	AddressCountry  string `json:"addressCountry,omitzero"`
}

// MonthBreakdown counts one set of a company's jobs in a month by value
// (app.employer_months): category, seniority, workplace type, each ISO
// country (a job in two counts in both), and pay by "<currency>/<unit>".
// Unknown values aren't counted.
type MonthBreakdown struct {
	Category  map[string]int      `json:"category,omitzero"`
	Seniority map[string]int      `json:"seniority,omitzero"`
	Workplace map[string]int      `json:"workplace,omitzero"`
	Country   map[string]int      `json:"country,omitzero"`
	Pay       map[string]MonthPay `json:"pay,omitzero"`
}

// MonthPay is the median bottom and top of one currency and unit's pay
// ranges, and how many paid jobs that is.
type MonthPay struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Jobs int     `json:"jobs"`
}
