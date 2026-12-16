package enrich

// The industry a company's ATS states, before (or without) the model call:
// SmartRecruiters and Zoho Recruit put one on each job, Workable on the
// account (every job carries it), in LinkedIn's industry names ("Computer
// Software", "Hospital & Health Care"). Mapped here onto our industries, only
// where the name means one of ours; a broad or mixed name ("Financial
// Services", "Human Resources", "Technology", "Health, Wellness and
// Fitness") maps to nothing, and the model decides.
//
// Read per employer over its open jobs (each facts round): the label most of
// them carry, when it is at least statedShare of the labelled ones and on at
// least statedMinJobs of them (a per-job label on a single job is often a
// recruiter's pick), or on any for an ATS that sets it per account. Never for
// an agency, staffing firm or marketplace: their jobs' labels are their
// clients'. Written only while the model hasn't answered (industry_key is
// null): the model reads the homepage too, so it wins.

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"go.laravel.com/db"

	"app/company"
)

const (
	// statedShare is the share of an employer's labelled open jobs the top label needs.
	statedShare = 0.8
	// statedMinJobs is the labelled open jobs the top label needs, where the ATS labels each job.
	statedMinJobs = 2
)

// labels is each of our industries with the ATS labels that mean it.
var labels = map[company.Industry][]string{
	"software":                 {"Computer Software", "Software"},
	"it_services":              {"Information Technology and Services", "IT Services", "Computer Networking"},
	"cybersecurity":            {"Computer and Network Security"},
	"hardware_semiconductors":  {"Computer Hardware", "Semiconductors", "Consumer Electronics"},
	"telecommunications":       {"Telecommunications", "Wireless"},
	"internet_marketplaces":    {"Internet"},
	"fintech":                  {"Fintech"},
	"banking":                  {"Banking", "Investment Banking"},
	"insurance":                {"Insurance"},
	"investment_management":    {"Investment Management", "Investment Banking/Venture", "Capital Markets", "Venture Capital", "Venture Capital & Private Equity"},
	"retail":                   {"Retail", "Supermarkets", "Wholesale", "Retail & Wholesale", "Import and Export", "Wholesale Trade/Import-Export"},
	"consumer_goods":           {"Consumer Goods", "Apparel and Fashion", "Cosmetics", "Luxury Goods and Jewelry", "Sporting Goods", "Furniture", "FMCG"},
	"food_beverage":            {"Food and Beverages", "Food Production", "Dairy", "Wine and Spirits", "FMCG/Foods/Beverage"},
	"hospitality_travel":       {"Hospitality", "Restaurants", "Leisure and Travel", "Leisure, Travel & Tourism", "Hotels and Lodging", "Travel and Tourism"},
	"healthcare_services":      {"Hospital and Health Care", "Medical Practice", "Mental Health Care", "Health Care", "Alternative Medicine"},
	"biotech_pharma":           {"Biotechnology", "Pharmaceuticals", "Pharma", "Pharmaceutical", "Pharma/Biotech"},
	"medical_devices":          {"Medical Device", "Medical Devices"},
	"education":                {"Education Management", "Primary/Secondary Education", "Higher Education", "E-Learning", "Professional Training", "Professional Training & Coaching", "Education"},
	"government_public_sector": {"Government Administration", "Public Safety", "Law Enforcement", "Military", "Judiciary", "Legislative Office", "Government", "Government & Public Sector", "Public Sector and Government"},
	"nonprofit":                {"Non-Profit Organization Management", "Nonprofit Organization Management", "Civic and Social Organization", "Philanthropy", "Fund-Raising", "Fundraising", "Religious Institutions", "Nonprofit Charitable Organizations", "NGO/Social Services", "Charity"},
	"media_entertainment":      {"Entertainment", "Media Production", "Broadcast Media", "Publishing", "Online Media", "Newspapers", "Music", "Motion Pictures and Film", "Animation", "Online Publishing", "Performing Arts"},
	"gaming":                   {"Computer Games"},
	"marketing_advertising":    {"Marketing and Advertising", "Public Relations", "Public Relations and Communications", "Advertising"},
	"staffing_recruiting":      {"Staffing and Recruiting", "Employment - Recruiting - Staffing", "Staffing/Employment Agencies", "Recruitment/Employment Firm"},
	"outsourcing_bpo":          {"Outsourcing/Offshoring", "Outsourcing"},
	"consulting":               {"Management Consulting"},
	"legal":                    {"Legal Services", "Law Practice", "Legal", "Alternative Dispute Resolution"},
	"accounting":               {"Accounting"},
	"real_estate":              {"Real Estate", "Commercial Real Estate", "Property & Real Estate", "Real Estate and Property", "Real Estate/Property Management"},
	"construction":             {"Construction", "Architecture and Planning", "Civil Engineering", "Architecture & Construction"},
	"manufacturing":            {"Machinery", "Industrial Automation", "Electrical and Electronic Manufacturing", "Electrical/Electronic Manufacturing", "Plastics", "Packaging and Containers", "Printing", "Textiles", "Paper and Forest Products", "Glass, Ceramics and Concrete", "Manufacturing", "Shipbuilding", "Railroad Manufacture"},
	"automotive":               {"Automotive"},
	"aerospace_defense":        {"Aviation and Aerospace", "Defense and Space"},
	"energy_utilities":         {"Oil and Energy", "Utilities", "Oil & Gas", "Energy and Utilities"},
	"climate_cleantech":        {"Renewables and Environment", "Renewable Energy"},
	"logistics_transportation": {"Logistics and Supply Chain", "Transportation/Trucking/Railroad", "Package/Freight Delivery", "Warehousing", "Maritime", "Logistics", "Transportation", "Shipping/Marine"},
	"agriculture":              {"Farming", "Ranching", "Fishery", "Agriculture"},
	"chemicals_materials":      {"Chemicals", "Mining and Metals", "Mining"},
}

var notLetterOrDigit = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// labelKey is a label in one spelling: lower case, "&" as "and", every other
// mark a space ("Hospital & Health Care" = "Hospital And Health Care").
func labelKey(label string) string {
	k := strings.ReplaceAll(strings.ToLower(label), "&", " and ")
	return strings.TrimSpace(notLetterOrDigit.ReplaceAllString(k, " "))
}

var byLabel = func() map[string]company.Industry {
	m := map[string]company.Industry{}
	for industry, ls := range labels {
		for _, l := range ls {
			m[labelKey(l)] = industry
		}
	}
	return m
}()

// industryFromLabel is one of ours for an ATS's industry label; "" when it means none of them, or several.
func industryFromLabel(label string) company.Industry {
	if label == "" {
		return ""
	}
	return byLabel[labelKey(label)]
}

// refreshStatedIndustry sets the ATS-stated industry of these employers where
// the model hasn't answered; how many changed.
func refreshStatedIndustry(ctx context.Context, ids []string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	type top struct {
		ID      string `db:"id"`
		Label   string `db:"label"`
		N       int    `db:"n"`
		Total   int    `db:"total"`
		Account bool   `db:"account"`
	}
	rows, err := db.Select[top](ctx, `
    with labelled as (
      select j.employer_id, j.industry as label, f.source
      from app.jobs j join crawl.feeds f on f.id = j.feed_id
      join app.employers e on e.id = j.employer_id
      where j.employer_id = any(?::uuid[])
        and j.status = 'open' and j.industry is not null
        and e.industry_key is null and e.kind not in ('agency', 'staffing', 'marketplace')
    ),
    counted as (
      -- The Workable label belongs to the account, the same on every job.
      select employer_id, label, count(*)::int as n, bool_and(source in ('workable')) as account,
        sum(count(*)) over (partition by employer_id)::int as total,
        row_number() over (partition by employer_id order by count(*) desc, label) as rank
      from labelled group by employer_id, label
    )
    select employer_id::text as id, label, n, total, account from counted where rank = 1`, uuidArray(ids))
	if err != nil {
		return 0, fmt.Errorf("stated industry: %w", err)
	}
	changed := 0
	for _, r := range rows {
		if float64(r.N) < statedShare*float64(r.Total) || (!r.Account && r.N < statedMinJobs) {
			continue
		}
		industry := industryFromLabel(r.Label)
		if industry == "" {
			continue
		}
		res, err := db.Exec(ctx, `update app.employers set industry = ?
			where id = ?::uuid and industry_key is null and industry is distinct from ?`, string(industry), r.ID, string(industry))
		if err != nil {
			return changed, fmt.Errorf("stated industry: %w", err)
		}
		n, _ := res.RowsAffected()
		changed += int(n)
	}
	return changed, nil
}

// uuidArray is ids as a Postgres uuid[] literal (bound as one text value).
func uuidArray(ids []string) string { return "{" + strings.Join(ids, ",") + "}" }
