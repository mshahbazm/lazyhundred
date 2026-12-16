package directory

import (
	"slices"
	"strings"
)

// RemoteLocation is the job-location token for remote jobs, wherever they
// are listed (Filters.Location).
const RemoteLocation = "REMOTE"

// regionNames are the regions the `region` filter takes: posting.Regions less
// WORLDWIDE, which is the `worldwide` filter.
var regionNames = []string{"EUROPE", "LATAM", "APAC", "AFRICA", "MENA", "EMEA", "NORTH_AMERICA"}

var (
	europe = strings.Fields("AD AL AT BA BE BG BY CH CY CZ DE DK EE ES FI FO FR GB GG GI GR HR HU IE IM IS IT JE LI LT LU LV MC MD ME MK MT NL NO PL PT RO RS RU SE SI SK SM UA VA XK")
	mena   = strings.Fields("AE BH DZ EG IL IQ IR JO KW LB LY MA OM PS QA SA SY TN TR YE")
	africa = strings.Fields("AO BF BI BJ BW CD CF CG CI CM CV DJ DZ EG EH ER ET GA GH GM GN GQ GW KE KM LR LS LY MA MG ML MR MU MW MZ NA NE NG RE RW SC SD SL SN SO SS ST SZ TD TG TN TZ UG YT ZA ZM ZW")
)

// regionCountries are the countries in each region. A country can be in more
// than one (Mexico is LATAM and NORTH_AMERICA, Egypt AFRICA, MENA and EMEA).
var regionCountries = map[string][]string{
	"EUROPE": europe,
	"MENA":   mena,
	"AFRICA": africa,
	"EMEA":   union(europe, mena, africa),
	// South, East, South-East and Central Asia, and Oceania.
	"APAC": strings.Fields("AF AU BD BN BT CN FJ FM HK ID IN JP KG KH KI KP KR KZ LA LK MH MM MN MO MV MY NP NR NZ PG PH PK PW SB SG TH TJ TL TM TO TV TW UZ VN VU WS"),
	// Mexico, Central and South America, and the Caribbean.
	"LATAM":         strings.Fields("AG AR BB BO BR BS BZ CL CO CR CU DM DO EC GD GT GY HN HT JM KN LC MX NI PA PE PR PY SR SV TT UY VC VE"),
	"NORTH_AMERICA": strings.Fields("CA MX US"),
}

// regionsOf maps a country to the regions it is in.
var regionsOf = func() map[string][]string {
	out := map[string][]string{}
	for _, region := range regionNames {
		for _, country := range regionCountries[region] {
			out[country] = append(out[country], region)
		}
	}
	return out
}()

// applicantTokens are the applicant-location tokens a job may list that let
// someone from country apply: the country, WORLDWIDE, and its regions.
func applicantTokens(country string) []string {
	return append([]string{country, "WORLDWIDE"}, regionsOf[country]...)
}

// countriesIn is every country of the regions.
func countriesIn(regions []string) []string {
	lists := make([][]string, len(regions))
	for i, r := range regions {
		lists[i] = regionCountries[r]
	}
	return union(lists...)
}

func union(lists ...[]string) []string {
	var out []string
	for _, list := range lists {
		for _, v := range list {
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}
