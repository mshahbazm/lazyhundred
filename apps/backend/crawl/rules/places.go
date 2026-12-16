package rules

// Where a job is, when the site names only a city or a region: "München",
// "Austin, TX", "Remote, North America". Rules and a fixed list of the world's
// towns (data/places.json, GeoNames towns of 1,000+ people), no AI.
//
//	LocateJobs(jobs)  fills each place's country where the text says it
//	RegionsIn(place)  the region tokens a place names (NORTH_AMERICA, EUROPE…)
//
// A doubtful town name (Cambridge: GB or US) is settled by the rest of the
// company's jobs; when nothing settles it, the country stays unknown.

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"

	"app/crawl/job"
	"app/crawl/text"
)

// data/places.json is built from GeoNames (cities1000 + admin1CodesASCII, CC BY 4.0) by `crawl:places` (commands/crawl_places.go).
//
//go:embed data/places.json
var placesJSON []byte

// placesFile is data/places.json.
type placesFile struct {
	// Town name key → [country, biggest population there], biggest first.
	Cities map[string][]townIn `json:"cities"`
	// State / province name key → its one country.
	Regions map[string]string `json:"regions"`
}

// townIn is one country having a town of a name, and the biggest such town's population.
type townIn struct {
	Country string
	People  float64
}

func (t *townIn) UnmarshalJSON(b []byte) error {
	var pair [2]json.RawMessage
	if err := json.Unmarshal(b, &pair); err != nil {
		return err
	}
	if err := json.Unmarshal(pair[0], &t.Country); err != nil {
		return err
	}
	return json.Unmarshal(pair[1], &t.People)
}

var (
	placesOnce sync.Once
	places     placesFile
	// German town names carry the river or area they're on ("Hanau am Main"), which job posts
	// leave out: those short forms, for the names nobody else has.
	shortNames map[string]string
)

func loadPlaces() {
	if err := json.Unmarshal(placesJSON, &places); err != nil {
		panic("rules: places.json: " + err.Error())
	}
	shortNames = map[string]string{}
	keys := make([]string, 0, len(places.Cities))
	for k := range places.Cities {
		keys = append(keys, k)
	}
	sort.Strings(keys) // one answer when two long names share a short form
	for _, full := range keys {
		short := nameSuffix.ReplaceAllString(full, "")
		if _, taken := places.Cities[short]; short != full && !taken {
			if _, seen := shortNames[short]; !seen {
				shortNames[short] = full
			}
		}
	}
}

func cities() map[string][]townIn {
	placesOnce.Do(loadPlaces)
	return places.Cities
}

func states() map[string]string {
	placesOnce.Do(loadPlaces)
	return places.Regions
}

var (
	notPlaceKeyChar = regexp.MustCompile(`[^\p{L}\p{N}' ]+`)
	spaces          = text.SpaceRun
)

// PlaceKey is the one spelling every lookup uses: lower case, no accents, single spaces.
func PlaceKey(name string) string {
	k := strings.ToLower(text.StripAccents(name))
	k = strings.ReplaceAll(k, "ß", "ss")
	k = notPlaceKeyChar.ReplaceAllString(k, " ")
	return strings.TrimSpace(spaces.ReplaceAllString(k, " "))
}

// How much bigger the biggest town of a name must be than the next country's to be sure.
const sureRatio = 5

// Written as US/Canadian addresses do: "Austin, TX", "Toronto, ON".
var (
	usStates    = set("AL AK AZ AR CA CO CT DE DC FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY PR")
	caProvinces = set("AB BC MB NB NL NS NT NU ON PE QC SK YT")
)

// Words in a location that are not a place (nor a region: "APAC" is also a town in Uganda).
// German too, as Personio offices are named: "Homeoffice", "Sonstiges" (other), "Mobiles Arbeiten".
var notPlaces = set("remote hybrid onsite on site anywhere home office global worldwide multiple locations various headquarters hq field flexible distributed nationwide virtual work from home wfh main central north south east west none other tbd n a apac emea latam amer namer noram mena homeoffice sonstiges sonstige mobiles arbeiten")

// NamesNoPlace says a location label is made only of words that name no place
// ("Remote", "Home Office", "Sonstiges"): nothing to look up. A site's address
// for such a label is the company's, not the job's.
func NamesNoPlace(label string) bool {
	words := strings.Fields(PlaceKey(label))
	if len(words) == 0 {
		return false
	}
	for _, w := range words {
		if !notPlaces[w] {
			return false
		}
	}
	return true
}

// States and areas written in the local language, where GeoNames uses English ("Bayern" is "Bavaria").
var localRegions = func() map[string]string {
	m := map[string]string{}
	for country, names := range map[string]string{
		"DE": "deutschlandweit|bundesweit|bayern|niedersachsen|nordrhein westfalen|nrw|hessen|sachsen|sachsen anhalt|rheinland pfalz|thuringen|suddeutschland|norddeutschland|ostdeutschland|westdeutschland",
		"AT": "niederosterreich|oberosterreich|karnten|steiermark|tirol",
		"CH": "zurich|bern|genf|geneve|tessin|ticino",
		"ES": "cataluna|catalunya|andalucia|comunidad de madrid|pais vasco",
		"IT": "lombardia|piemonte|toscana|sicilia|sardegna",
	} {
		for _, n := range strings.Split(names, "|") {
			m[n] = country
		}
	}
	return m
}()

// stateCountry is the country a state or local region of this key is in ("" when none).
func stateCountry(key string) string {
	if c, ok := states()[key]; ok {
		return c
	}
	return localRegions[key]
}

var (
	// Words around a place name that aren't part of it: "Region Stuttgart", "Greater London".
	areaWords = regexp.MustCompile(`^(?:greater|region|metropolitan area|metro area|area|metropolregion|grossraum|raum)\s+|\s+(?:area|region|metro|metropolitan area|metro area)$`)
	// German short town names: "Hanau am Main", "Marburg an der Lahn".
	nameSuffix   = regexp.MustCompile(` (?:am|an der|an den|im|in der|ob der|bei|auf der|vor der) .+$`)
	pieceSplit   = regexp.MustCompile(` ?(?:[,;|/·•()>]| [-–—] ) ?`)
	postcode     = regexp.MustCompile(`^\d{4,5} | \d{4,5}$`)
	twoCapitals  = regexp.MustCompile(`^[A-Z]{2}$`)
	townAndState = regexp.MustCompile(`^(.+) ([A-Z]{2})$`)
	umlauts      = strings.NewReplacer("ä", "ae", "Ä", "ae", "ö", "oe", "Ö", "oe", "ü", "ue", "Ü", "ue")
)

type regionWord struct {
	re     *regexp.Regexp
	region string
}

var regionWords = []regionWord{
	{regexp.MustCompile(`(?i)\b(worldwide|anywhere|global(ly)?)\b`), job.Worldwide},
	{regexp.MustCompile(`(?i)\b(north america|americas|na|namer|noram|amer)\b`), job.NorthAmerica},
	{regexp.MustCompile(`(?i)\b(latam|latin america|south america|central america)\b`), job.LATAM},
	{regexp.MustCompile(`(?i)\bemea\b`), job.EMEA},
	{regexp.MustCompile(`(?i)\b(europe|eu|european union)\b`), job.Europe},
	{regexp.MustCompile(`(?i)\b(apac|asia pacific|asia)\b`), job.APAC},
	{regexp.MustCompile(`(?i)\b(mena|middle east)\b`), job.MENA},
	{regexp.MustCompile(`(?i)\bafrica\b`), job.Africa},
}

// parts are the pieces of a place's text: "Remote - Austin, TX (US)" → Remote, Austin, TX, US;
// "US > Arizona > Chandler" → US, Arizona, Chandler.
func parts(p job.Place) []string {
	var out []string
	for _, s := range []string{p.AddressLocality, p.AddressRegion} {
		if s == "" {
			continue
		}
		// One space per run first, as the split's pattern expects.
		for _, piece := range pieceSplit.Split(spaces.ReplaceAllString(s, " "), -1) {
			if piece = strings.TrimSpace(piece); piece != "" {
				out = append(out, piece)
			}
		}
	}
	return out
}

// IsoPlace is the place with AddressCountry an ISO code or empty: a country
// name the site wrote becomes its code; anything else there ("EMEA",
// "Worldwide", a town) is text about the place, kept in its region (or
// locality), where LocateJobs and RegionsIn read it.
func IsoPlace(p job.Place) job.Place {
	written := p.AddressCountry
	if written == "" {
		return p
	}
	if code := text.CountryCode(written); code != "" {
		p.AddressCountry = code
		return p
	}
	p.AddressCountry = ""
	said := func(s string) bool { return s != "" && strings.Contains(PlaceKey(s), PlaceKey(written)) }
	switch {
	case said(p.AddressRegion) || said(p.AddressLocality):
	case p.AddressRegion == "":
		p.AddressRegion = written
	case p.AddressLocality == "":
		p.AddressLocality = written
	default:
		p.AddressRegion = p.AddressRegion + ", " + written
	}
	return p
}

// RegionsIn is every region token the place's text names, in Regions order.
func RegionsIn(p job.Place) []string {
	t := strings.Join(parts(p), " | ")
	var out []string
	for _, rw := range regionWords {
		if rw.re.MatchString(t) {
			out = append(out, rw.region)
		}
	}
	return out
}

// weighed is a candidate country for a place and the most people of a town (or state) of that name in it.
type weighed struct {
	country string
	people  float64
}

// reading is what one place's text says. named: the text names the country (or
// a US state, "Austin, TX"), so it is certain. candidates: countries with a
// town or state by that name, biggest first.
type reading struct {
	named      string
	candidates []weighed
}

// A town this big may be followed by its district ("Berlin Spandau", "München Schwabing").
const districtTown = 100_000

// townKey is the key of the town or state a piece names, read past what's
// around it: a postcode ("68229 Mannheim"), a district after a big town
// ("Berlin Spandau"), an umlaut GeoNames spells out ("Ibbenbüren": ibbenbueren),
// a dropped suffix ("Hanau": hanau am main).
func townKey(piece, key string) string {
	cs := cities()
	known := func(k string) bool { return len(cs[k]) > 0 || stateCountry(k) != "" }
	if known(key) {
		return key
	}
	bare := replaceFirst(postcode, key, "")
	if bare != key && known(bare) {
		return bare
	}
	spelled := replaceFirst(postcode, PlaceKey(umlauts.Replace(piece)), "")
	if spelled != bare && known(spelled) {
		return spelled
	}
	if long, ok := shortNames[bare]; ok {
		return long
	}
	words := strings.Split(bare, " ")
	for n := len(words) - 1; n >= 1; n-- {
		head := strings.Join(words[:n], " ")
		if t := cs[head]; !notPlaces[head] && len(t) > 0 && t[0].People >= districtTown {
			return head
		}
	}
	return key
}

// A state counts like a large city (below worldCity) against towns of the same name ("Münster" DE vs Munster IE).
const stateWeight = 500_000

// weights keeps each candidate country's weight in the order first seen (ties keep it).
type weights struct {
	order []weighed
	at    map[string]int
}

func (w *weights) weigh(country string, people float64) {
	if w.at == nil {
		w.at = map[string]int{}
	}
	if i, ok := w.at[country]; ok {
		w.order[i].people = max(w.order[i].people, people)
		return
	}
	w.at[country] = len(w.order)
	w.order = append(w.order, weighed{country, people})
}

func (w *weights) has(country string) bool { _, ok := w.at[country]; return ok }

func readPlace(p job.Place) reading {
	if p.AddressCountry != "" {
		return reading{named: p.AddressCountry}
	}
	cs := cities()
	var w weights
	named := ""
	sawTown := false
	// A country name that is also a town or a state ("Holland", "Georgia"): a state, province or
	// country after it that has that town or state makes it theirs ("Holland, MI", "Georgia, USA").
	countryTown := ""
	placesIn := func(name string) map[string]bool {
		in := map[string]bool{}
		for _, t := range cs[name] {
			in[t.Country] = true
		}
		if c := stateCountry(name); c != "" {
			in[c] = true
		}
		return in
	}
	setNamed := func(c string) {
		if named == "" {
			named = c
		}
	}

	for _, piece := range parts(p) {
		key := areaWords.ReplaceAllString(PlaceKey(piece), "")
		if key == "" || notPlaces[key] {
			continue
		}
		capitals := twoCapitals.MatchString(piece)
		// Two capitals after a town: a US state or Canadian province ("Austin, TX"), else a country code.
		if capitals && sawTown {
			if usStates[piece] && w.has("US") {
				setNamed("US")
				continue
			}
			if caProvinces[piece] && w.has("CA") {
				setNamed("CA")
				continue
			}
		}
		if countryTown != "" {
			after := ""
			switch {
			case usStates[piece]:
				after = "US"
			case caProvinces[piece]:
				after = "CA"
			default:
				after = stateCountry(key)
				if after == "" {
					after = text.CountryCode(piece)
				}
			}
			if after != "" && placesIn(countryTown)[after] {
				named, countryTown = after, ""
				continue
			}
		}
		// A state after a town in that state's country: "Atlanta, Georgia" is the US state, not the country.
		if sawTown {
			if state := stateCountry(key); state != "" && w.has(state) {
				setNamed(state)
				continue
			}
		}
		// "NA" in a job location means North America, not Namibia.
		country := ""
		if len([]rune(piece)) > 2 || (capitals && piece != "NA") {
			country = text.CountryCode(piece)
		}
		if country != "" {
			if named == "" && !sawTown {
				countryTown = townKey(piece, key)
			}
			setNamed(country)
			continue
		}
		if usStates[piece] {
			setNamed("US")
			continue
		}
		if sawTown {
			continue // the first town or state names the place; later pieces only qualify it
		}
		// A town and its state in one piece, without the comma: "Fresno CA", "Toronto ON".
		if m := townAndState.FindStringSubmatch(piece); m != nil {
			c := ""
			if usStates[m[2]] {
				c = "US"
			} else if caProvinces[m[2]] {
				c = "CA"
			}
			if c != "" {
				hasTown := false
				for _, t := range cs[PlaceKey(m[1])] {
					hasTown = hasTown || t.Country == c
				}
				if hasTown {
					setNamed(c)
					sawTown = true
					continue
				}
			}
		}
		town := townKey(piece, key)
		if state := stateCountry(town); state != "" {
			w.weigh(state, stateWeight)
		}
		for _, t := range cs[town] {
			w.weigh(t.Country, t.People)
		}
		sawTown = len(w.order) > 0
	}
	candidates := append([]weighed(nil), w.order...)
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].people > candidates[j].people })
	return reading{named: named, candidates: candidates}
}

// A city this big wins over the company's other countries (a German company's "London" job is in London, GB).
const worldCity = 1_000_000

// LocateJobs fills AddressCountry on every place whose text names its country,
// a state, or a town. A name several countries share takes the country the
// company's other jobs are in; with no help from them, only a sure name is
// used. Places the site already gave a country keep it.
func LocateJobs(jobs []job.Posting) []job.Posting {
	readings := make([][]reading, len(jobs))
	// Where this company surely hires, and how often: countries named outright, and names only one country has.
	companyCountries := map[string]int{}
	for i, j := range jobs {
		readings[i] = make([]reading, len(j.JobLocation))
		for k, p := range j.JobLocation {
			r := readPlace(p)
			readings[i][k] = r
			sure := r.named
			if sure == "" && len(r.candidates) == 1 {
				sure = r.candidates[0].country
			}
			if sure != "" {
				companyCountries[sure]++
			}
		}
	}
	decide := func(r reading) string {
		if r.named != "" {
			return r.named
		}
		if len(r.candidates) == 0 {
			return ""
		}
		top := r.candidates[0]
		if top.people >= worldCity {
			return top.country
		}
		// The candidate country the company hires in most.
		best, bestCount := "", 0
		for _, c := range r.candidates {
			if n := companyCountries[c.country]; n > bestCount {
				best, bestCount = c.country, n
			}
		}
		if best != "" {
			return best
		}
		if len(r.candidates) == 1 || top.people >= r.candidates[1].people*sureRatio {
			return top.country
		}
		return ""
	}
	out := make([]job.Posting, len(jobs))
	for i, j := range jobs {
		out[i] = j
		if len(j.JobLocation) == 0 {
			continue
		}
		located := make([]job.Place, len(j.JobLocation))
		for k, p := range j.JobLocation {
			if p.AddressCountry == "" {
				p.AddressCountry = decide(readings[i][k])
			}
			located[k] = p
		}
		out[i].JobLocation = located
	}
	return out
}

// ── where a company is ──────────────────────────────────────────────────────

// Country domains sold as generic ones (.io, .co, .ai…): they say nothing about where a company is.
var genericCountryDomains = set("ac ad ai am as bz cc cd co dj fm gg gl gy io la li ly me ms mu nu pw sc sh so st sx tk to tv vc vg ws")

// CountryOfDomain is the country a website's domain belongs to: pavago.de → DE, acme.co.uk → GB, ramp.com → "".
func CountryOfDomain(domain string) string {
	labels := strings.Split(domain, ".")
	tld := strings.ToLower(labels[len(labels)-1])
	if len(tld) != 2 || genericCountryDomains[tld] {
		return ""
	}
	if tld == "uk" {
		return text.CountryCode("GB")
	}
	return text.CountryCode(strings.ToUpper(tld))
}

// JobPlaceCount is one row of a company's open jobs, grouped by place.
type JobPlaceCount struct {
	Country string
	City    string
	Jobs    int
}

// EmployerPlaces is where a company is based, as far as we can tell.
type EmployerPlaces struct {
	HQCountry string
	HQCity    string
	// Every country its open jobs are in, most jobs first.
	HiresFrom []string
}

// townOf is the one town a location names: "Austin, TX" → Austin, "London,
// Ontario" → London. Not a list of towns ("Karachi, Lahore"), a country, a state or "Remote".
func townOf(locality string) string {
	ps := parts(job.Place{AddressLocality: locality})
	if len(ps) == 0 {
		return ""
	}
	first := ps[0]
	key := PlaceKey(first)
	if len(cities()[key]) == 0 || notPlaces[key] || text.CountryCode(first) != "" {
		return ""
	}
	if len(ps) > 1 {
		second := ps[1]
		next := PlaceKey(second)
		if next != "" && len(cities()[next]) > 0 && states()[next] == "" && localRegions[next] == "" && text.CountryCode(second) == "" {
			return ""
		}
	}
	return first
}

// A country holds "most" of a company's jobs at this share (Oatly, Swedish, has 56% of its jobs in the US).
const mostShare = 0.6

// PlacesOfEmployer works out where a company is: its website's country domain,
// otherwise the country most of its jobs are in (when one clearly leads). The
// city is the one most of its jobs in that country are in. Unknown stays "".
func PlacesOfEmployer(website string, rows []JobPlaceCount) EmployerPlaces {
	var perCountry weights
	counts := map[string]int{}
	located := 0
	for _, r := range rows {
		if twoCapitals.MatchString(r.Country) {
			perCountry.weigh(r.Country, 0)
			counts[r.Country] += r.Jobs
			located += r.Jobs
		}
	}
	hires := make([]string, len(perCountry.order))
	for i, c := range perCountry.order {
		hires[i] = c.country
	}
	sort.SliceStable(hires, func(i, j int) bool { return counts[hires[i]] > counts[hires[j]] })
	hq := CountryOfDomain(website)
	if hq == "" && len(hires) > 0 && float64(counts[hires[0]]) >= max(2, float64(located)*mostShare) {
		hq = hires[0]
	}
	var perCity weights
	cityJobs := map[string]int{}
	for _, r := range rows {
		if r.Country != hq { // as written: with no HQ country, the rows with none
			continue
		}
		if city := townOf(r.City); city != "" {
			perCity.weigh(city, 0)
			cityJobs[city] += r.Jobs
		}
	}
	city := ""
	for _, c := range perCity.order {
		if cityJobs[c.country] > cityJobs[city] {
			city = c.country
		}
	}
	if cityJobs[city] < 2 {
		city = ""
	}
	return EmployerPlaces{HQCountry: hq, HQCity: city, HiresFrom: hires}
}

// replaceFirst replaces only the first match, as a JavaScript replace without the g flag does.
func replaceFirst(re *regexp.Regexp, s, with string) string {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return s
	}
	return s[:loc[0]] + with + s[loc[1]:]
}
