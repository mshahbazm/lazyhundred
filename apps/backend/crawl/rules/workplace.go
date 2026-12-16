package rules

import (
	"strings"

	"app/crawl/job"
)

// ── remote / hybrid / on-site ───────────────────────────────────────────────

var (
	// "Hybrid" about the job, not the tech: "hybrid cloud", "hybrid app", "hybrid vehicle".
	hybrid = js(`\bh[yií]brid[oae]?\b(?![- ]?(cloud|apps?|mobile|infrastructure|vehicles?|electric|cars?|engines?|systems?|solutions?|architectures?|integrations?|deployments?|teaching|learning|events?|meetings?|seeds?|power|energy|it\b|it environments?|workflows?|models? of care|approaches|threats?|warfare|networks?|storage|data))`, "i")
	// Some days in the office: "three days on site", "in the office 2 days a week". Five is on-site.
	hybridDays = re(`\b([1-4]|one|two|three|four)( (to|or|-) ([1-4]|two|three|four))? days? (a |per |each )?(week )?(in (the |our |an )?office|on[- ]?site|in[- ]person)\b|\bin (the )?office ([1-4]|one|two|three|four)( (to|or|-) ([1-4]|two|three|four))? days?\b`, "i")
	// German, French, Spanish, Portuguese, Italian: partial home working is hybrid.
	hybridLocal   = re(`\b(homeoffice|home-office|mobiles arbeiten|mobile arbeit|t[ée]l[ée]travail|modalidad h[ií]brida|lavoro ibrido|ibrido)\b`, "i")
	remotePhrases = js(`\b(fully remote|full remote|100\s?% remote|remote[- ](position|role|job|first|based|opportunity)|(this|the) (role|position|job|opportunity) is (fully |100% |completely )?remote|work from home(?! days?)|work from anywhere|telecommut|(location|workplace|work type|position type|job type|work model)\s*:\s*remote|remote\s*\((us|usa|uk|eu|emea|latam|apac|worldwide|global|anywhere)\))`, "i")
	remoteLocal   = re(`\b(100\s?% (homeoffice|home office|t[ée]l[ée]travail|remoto)|vollständig (remote|im homeoffice)|komplett (remote|im homeoffice)|t[ée]l[ée]travail (complet|total|à 100)|trabajo remoto|teletrabajo|(en|em|da) remoto|remoto 100|(modalidad|modelo|trabalho)\s*:?\s*remoto)\b`, "i")
	// "This is not a remote role", "remote work is not possible".
	notRemote = js(`\b(not|isn't|cannot be|can't be) (a |an )?(fully |100% )?remote\b(?! (sensing|monitoring|patient))|\bno remote\b|\bremote (work )?is not (possible|available|an option)|\bnot (eligible|available) for remote`, "i")
	// "Presencial" about the work, not "entrevista presencial" (an interview in person).
	onsite = re(`\b(on[- ]?site|in[- ]office|in the office|in[- ]person (role|position|job)|(modelo|modalidad|modalidade|formato|regime)( de trabajo| de trabalho| de contratação)?\s*:?\s*presencial|(trabajo|trabalho|100\s?%)\s*presencial)\b`, "i")
	// The bare word, but not "remote sensing", "remote monitoring", "remote control".
	remoteWord  = js(`\bremote\b(?! (sensing|monitoring|patient|control|access|desktop|management|support tools?|viewing|area|areas|location|locations|sites?|communities|villages?|regions?))`, "i")
	remoteTitle = re(`\b(work from home|wfh|homeoffice|remoto)\b`, "i")
	hybridPlace = re(`\bhybrid\b`, "i")
	remotePlace = re(`\b(remote|work from home|wfh|home[- ]based|telecommute|anywhere|remoto|t[ée]l[ée]travail)\b`, "i")
)

// Below the head (Enrich), where a posting also states its workplace ("Work
// model: Hybrid", "This role is onsite, Monday to Friday") among company
// boilerplate ("we're a remote-first company", "hybrid working for eligible
// roles"), only statements about this job count: the role, a labelled field,
// or a days-in-office rule. Each says one workplace; a text whose statements
// disagree says none.
const (
	role  = `(?:\b(?:this|the) (?:role|position|job|opportunity|vacancy)|(?:^|[-•*·] )role)`
	field = `(?:location|workplace|workplace type|work type|work model|working model|work arrangement|work setting|work location|position type|job type|work mode|arbeitsmodell|modalidad|modalidade|modelo de trabajo|modelo de trabalho|modalit[ée] de travail)\s*:\s*\(?`
)

var (
	sureRemote = js(role+` is (?:a )?(?:fully |100% |completely |entirely )?remote\b(?! (?:sensing|monitoring|patient))|\bthis is an? (?:fully |100% |completely )?remote (?:role|position|job|opportunity)\b|\b(?:fully|100\s?%|completely) remote (?:role|position|job|opportunity)\b|\b`+field+`(?:fully |100% )?remote\b(?!\s*(?:\/|or|-|–)\s*(?:hybrid|on[- ]?site|office))`, "im")
	// A hybrid policy said of some roles only ("hybrid working where possible", "for eligible roles") is not this job's.
	sureHybrid = js(role+` is (?:a )?hybrid\b|\bthis is an? hybrid (?:role|position|job|opportunity)\b|\b`+field+`hybrid\b|\bhybrid (?:work(?:ing)?|role|position|schedule|work model|working model|work arrangement|arrangement|model)\b(?!\*)(?![^.\n]{0,60}\b(?:where (?:possible|applicable|appropriate)|when (?:possible|applicable)|eligible|depending on|dependent on|for (?:some|certain|most|many|our office|office[- ]based|corporate) |role permitting|if applicable|in (?:some|certain) roles))`, "im")
	sureOnsite = re(role+` is (?:a |an )?(?:100% |fully |entirely |strictly |exclusively )?(?:on[- ]?site|in[- ]office|in[- ]person|office[- ]based)\b|\b`+field+`(?:100% |fully )?(?:on[- ]?site|in[- ]office|in[- ]person|office[- ]based|presencial|présentiel)\b|\b(?:on[- ]?site|in[- ]office|in the office|in[- ]person) (?:five|5) days\b|\b(?:five|5) days (?:a|per) week (?:on[- ]?site|in[- ]office|in the office|in[- ]person)\b|\bthis is an? (?:100% |fully )?(?:on[- ]?site|in[- ]office|office[- ]based|in[- ]person) (?:role|position|job)\b|\bnot an? (?:fully )?remote (?:role|position|job)\b|\bremote (?:work )?is not (?:possible|available|an option)\b|\b(?:fully|100\s?%) (?:on[- ]?site|in[- ]office|office[- ]based|presencial|en pr[ée]sentiel)\b|\boffice attendance (?:is )?(?:mandatory|required)\b|\b(?:do not|don't|does not|doesn't) offer remote(?:[- ]only)? (?:work|roles|positions|options)\b|^[-•*·]?\s*presencial\b|\bmodalidad(?: de trabajo)? presencial\b`, "im")

	// LinkedIn's workplace tag, which employers put in the text for LinkedIn's own field: "#LI-Hybrid".
	linkedinTag = re(`#LI-(remote|hybrid|on-?site)\b`, "i")
	tagged      = map[string]job.WorkplaceType{"remote": job.Remote, "hybrid": job.Hybrid, "onsite": job.Onsite, "on-site": job.Onsite}
)

// WorkplaceFrom is where the job is done, from its title, places and text (head = Enrich's head, rest = the text after it).
func WorkplaceFrom(title, text string, places []job.Place, rest string) job.WorkplaceType {
	places = plainPlaces(places)
	if hybrid.MatchString(title) {
		return job.Hybrid
	}
	if remoteWord.MatchString(title) || remoteTitle.MatchString(title) {
		return job.Remote
	}
	// The ATS's location field: "Remote - US", "Hybrid (Berlin)", "Anywhere".
	labels := make([]string, len(places))
	for i, p := range places {
		labels[i] = joinNonEmpty(", ", p.AddressLocality, p.AddressRegion)
	}
	placeText := strings.Join(labels, " | ")
	if hybridPlace.MatchString(placeText) {
		return job.Hybrid
	}
	if remotePlace.MatchString(placeText) {
		return job.Remote
	}
	// The employer's own tag outranks what the words suggest; two different tags say nothing.
	var tags []job.WorkplaceType
	for _, m := range linkedinTag.FindAllStringSubmatch(text+"\n"+rest, -1) {
		tags = appendNew(tags, tagged[strings.ToLower(m[1])])
	}
	if len(tags) == 1 {
		return tags[0]
	}
	if notRemote.MatchString(text) {
		if hybrid.MatchString(text) {
			return job.Hybrid
		}
		return job.Onsite
	}
	if hybrid.MatchString(text) || hybridDays.MatchString(text) {
		return job.Hybrid
	}
	if remotePhrases.MatchString(text) || remoteLocal.MatchString(text) {
		return job.Remote
	}
	if hybridLocal.MatchString(text) {
		return job.Hybrid
	}
	if onsite.MatchString(text) {
		return job.Onsite
	}
	if remoteWord.MatchString(text) {
		return job.Remote
	}
	return statedWorkplace(rest)
}

// statedWorkplace is what the rest of the text states about this job's workplace: one answer, or none when it says several.
func statedWorkplace(text string) job.WorkplaceType {
	if text == "" {
		return ""
	}
	var said []job.WorkplaceType
	if sureOnsite.MatchString(text) {
		said = append(said, job.Onsite)
	}
	if sureHybrid.MatchString(text) || hybridDays.MatchString(text) {
		said = append(said, job.Hybrid)
	}
	if sureRemote.MatchString(text) {
		said = append(said, job.Remote)
	}
	if len(said) == 1 {
		return said[0]
	}
	return ""
}

func joinNonEmpty(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, sep)
}

// ── who can apply ───────────────────────────────────────────────────────────

var (
	// "Worldwide" about the applicant only: "80 locations worldwide" or "customers
	// worldwide" describes the company, not who may apply. "Work from anywhere
	// for 4 weeks a year" is a perk of an office job.
	worldwide = js(`\b((work|working|remote(ly)?|apply|hire|hiring|live|living|based|candidates?)\b[^.\n]{0,20}\banywhere in the world|global(ly)? remote(?! (hq|headquarters|company|team|culture))|remote[- ]global|from any country|any time ?zone|work from anywhere(?![^.\n]{0,25}\b(days?|weeks?|months?)\b)(?! in (?!the world)))\b|\b(remote|hire|hiring|apply|applicants?|candidates?|based|located|open to)\b[^.\n]{0,30}\bworldwide\b|\bworldwide\b[^.\n]{0,15}\bremote\b`, "i")
	// The text ties the applicant to one place, so "worldwide" elsewhere in it isn't about them.
	tiedToPlace = re(`\b(must|need to|needs to|required to|should)\b[^.\n]{0,20}\b(be )?(located|based|resid(e|ing)|liv(e|ing))\b[^.\n]{0,10}\bin\b|\b(authori[sz]ed|eligible|legally able) to work in\b|\b(candidates?|applicants?|you)\b[^.\n]{0,25}\b(based|located|residing|living) (in|near)\b|\b(commut|relocat)|\bwithin commuting distance\b`, "i")
	// A title naming a country or region ("Account Executive, US", "Sales Manager (DACH)") isn't open to the world.
	placeInTitle = re(`\b(US|USA|U\.S\.?|UK|United States|United Kingdom|Canada|Mexico|Brazil|Germany|France|Spain|Italy|Netherlands|Poland|India|Pakistan|Philippines|Singapore|Japan|China|Korea|Australia|DACH|Nordics?|Benelux|Iberia|ASEAN|ANZ|AMER|AMERICAS|EMEA|APAC|LATAM|MENA|Europe|Asia|Africa|North America|(East|West|Central|North|South)(ern)? Region)\b`, "")
	isoCountry   = re(`^[A-Z]{2}$`, "")
)

// aboutApplicant matches a place named about the applicant, not the company:
// "candidates based in Pakistan", "Hiring in: Mexico, Brazil, Pakistan",
// "Philippines-based", "Remote (LATAM)". "Offices in the US, APAC and India" is the company's.
func aboutApplicant(place string) matcher {
	// The place's name must be in the text at all: a cheap test first (the full pattern is slow on RE2).
	return guarded{re(`(?:`+place+`)`, "i"), re(`\b(based|located|residing|reside|living|live|candidates?|applicants?|talent|hiring|hire|open to|remote|work(ing)? from|anywhere in|eligible|only)\b[^.\n]{0,60}\b(`+place+`)\b|\b(`+place+`)(\s*[-–]\s*|\s+)(based|only|residents?|candidates?|applicants?|time ?zones?|hours)\b|\(\s*(remote[,\s-]*)?(`+place+`)\s*\)`, "i")}
}

// guarded runs a slow pattern only when a fast one that every match of it needs matches.
type guarded struct{ need, full matcher }

func (g guarded) MatchString(s string) bool { return g.need.MatchString(s) && g.full.MatchString(s) }

type whoRule struct {
	re    matcher
	where string
}

var who = []whoRule{
	{aboutApplicant(`LATAM|Latin America|South America|Central America`), job.LATAM},
	{aboutApplicant(`EMEA`), job.EMEA},
	{aboutApplicant(`APAC|Asia[- ]Pacific`), job.APAC},
	{aboutApplicant(`MENA|Middle East`), job.MENA},
	{re(`\b(based in|residing in|located in|from) (the )?(EU|Europe)\b|\bEurope(an)? (only|time ?zones?|based)\b`, "i"), job.Europe},
	{re(`\b(based in|residing in|located in|from) (the )?Africa\b|\bAfrica(n)? (only|based)\b`, "i"), job.Africa},
	{aboutApplicant(`Philippines|Filipino`), "PH"},
	{aboutApplicant(`Pakistan`), "PK"},
	{aboutApplicant(`India`), "IN"},
	// About the candidate only: "supporting U.S.-based clients" is the normal
	// offshore case and must not read as "US only".
	{re(`\b(U\.?S\.?|United States)[- ](only|residents?|citizens?)\b|\b(U\.?S\.?|United States)[- ]based (candidates?|applicants?|only|residents?|individuals?)\b|\b(must|need to) (be )?(reside|live|located|based) in the (U\.?S\.?|United States)\b|\bauthori[sz]ed to work in the (U\.?S\.?|United States)\b`, "i"), "US"},
}

// ApplicantLocationsFrom is who may apply from where (ISO codes or region
// tokens), or nil. What the description says comes first; otherwise the
// job's own places: a region in a location ("Remote, North America"), or the
// countries the job is in (an office in Berlin, or "Remote · Colombia", is
// for people who can work in that country).
//
// WORLDWIDE is what someone abroad filters on, so it needs a remote job, no
// country or region anywhere, and no "must be located in…" in its text.
// text starts with the title line (Enrich's head).
func ApplicantLocationsFrom(text string, places []job.Place, workplace job.WorkplaceType) []string {
	places = plainPlaces(places)
	var countries, regions []string
	for _, p := range places {
		if p.AddressCountry != "" && isoCountry.MatchString(p.AddressCountry) {
			countries = append(countries, p.AddressCountry)
		}
		regions = append(regions, RegionsIn(p)...)
	}
	// What the text names counts only when the job's places don't say
	// otherwise: a job in Amman "from Morocco to Pakistan" is not for Pakistan,
	// and a job in Sydney "growing across APAC" is not for all of APAC.
	var found []string
	for _, w := range who {
		if (len(countries) == 0 || has(countries, w.where)) && w.re.MatchString(text) {
			found = append(found, w.where)
		}
	}
	// Anywhere, for real: a remote job whose title, places and text name no
	// country or region, and nothing tying the applicant to a place.
	title, _, _ := strings.Cut(text, "\n")
	worldwideOK := workplace == job.Remote && len(found) == 0 && everyPlace(places, isAnywhere) && !placeInTitle.MatchString(title) && !tiedToPlace.MatchString(text)
	if worldwideOK && (worldwide.MatchString(text) || somePlace(places, saysWorldwide)) {
		return []string{job.Worldwide}
	}
	if len(found) > 0 {
		return appendNew(appendNew(nil, found...), countries...)
	}
	all := appendNew(nil, countries...)
	for _, r := range regions {
		if r != job.Worldwide {
			all = appendNew(all, r)
		}
	}
	if len(all) == 0 {
		return nil
	}
	return all
}

func everyPlace(places []job.Place, f func(job.Place) bool) bool {
	for _, p := range places {
		if !f(p) {
			return false
		}
	}
	return true
}

func somePlace(places []job.Place, f func(job.Place) bool) bool {
	for _, p := range places {
		if f(p) {
			return true
		}
	}
	return false
}

var worldwideWord = re(`\b(worldwide|anywhere|global(ly)?)\b`, "i")

// saysWorldwide: "Worldwide", "Global", "Anywhere"; not just "Remote", which says nothing about where from.
func saysWorldwide(p job.Place) bool {
	return worldwideWord.MatchString(p.AddressLocality + " " + p.AddressRegion + " " + p.AddressCountry)
}

var (
	// A place that names nowhere in particular: "Remote", "Worldwide", "Home based - Global".
	anywhereWord = re(`^(remote|anywhere|worldwide|global(ly)?|work from anywhere|home[- ]based|wfh|distributed|fully remote|100% remote)$`, "i")
	placeCuts    = re(` ?(?:[,;|/·•()]| [-–—] |-) ?`, "")
)

func isAnywhere(p job.Place) bool {
	if p.AddressCountry != "" && isoCountry.MatchString(p.AddressCountry) {
		return false
	}
	var pieces []string
	for _, s := range []string{p.AddressLocality, p.AddressRegion, p.AddressCountry} {
		if s == "" {
			continue
		}
		for _, piece := range placeCuts.Split(s, -1) {
			if piece = jsTrim(piece); piece != "" {
				pieces = append(pieces, piece)
			}
		}
	}
	if len(pieces) == 0 {
		return false
	}
	for _, piece := range pieces {
		if !anywhereWord.MatchString(piece) {
			return false
		}
	}
	return true
}
