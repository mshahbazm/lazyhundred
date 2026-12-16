package rules

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"app/crawl/job"
)

// ── requirements: visa, years of experience, schooling ──────────────────────

// SplitSentences cuts one line into sentences. A sentence ends before a
// capital, or before a number after a word ("…processes. 10–12 years
// preferred"), not after an abbreviation ("approx. 5", "e.g. 3").
func SplitSentences(line string) []string {
	var out []string
	start := 0
	for i := 0; i < len(line); i++ {
		c := line[i]
		if c != '.' && c != '!' && c != '?' {
			continue
		}
		space := i + 1
		end := space
		for end < len(line) {
			r, w := utf8.DecodeRuneInString(line[end:])
			if !isJSSpace(r) {
				break
			}
			end += w
		}
		if end == space {
			continue
		}
		i = end - 1
		if end >= len(line) {
			continue
		}
		next := line[end]
		capital := next >= 'A' && next <= 'Z'
		digitAfterWord := next >= '0' && next <= '9' && space >= 5 && fourLower(line[space-5:space-1])
		if !capital && !digitAfterWord {
			continue
		}
		out = append(out, line[start:space])
		start = end
	}
	return append(out, line[start:])
}

func fourLower(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return len(s) == 4
}

var newlines = re(`\n+`, "")

// sentences are the text's lines (bullets, paragraphs), each cut into sentences.
func sentences(text string) []string {
	var out []string
	for _, line := range newlines.Split(PlainSpaces(text), -1) {
		out = append(out, SplitSentences(line)...)
	}
	return out
}

// ── visa ────────────────────────────────────────────────────────────────────

var (
	visaContext = re(`\b(visas?|h-?1b|work (permit|authori[sz]ation)|immigration|sponsor(ship)? (for )?(employment|work)|authori[sz]ed to work|right to work|employment authori[sz]ation|eligib)`, "i")
	visaNo      = []matcher{
		re(`\b(unable|not able|cannot|can ?not|can't|will not|won't|do not|don't|does not|doesn't|are not|is not|aren't|isn't|not in a position)\b(to )?[^.\n]{0,15}\b(offer(ing)?|provid(e|ing)|sponsor(ing)?|support(ing)?)\b[^.\n]{0,40}\b(sponsor(ship)?|visas?|h-?1b)\b`, "i"),
		re(`\bno (visa |work |h-?1b |immigration |employment )?sponsorship\b`, "i"),
		re(`\bwithout (the need for |requiring |needing |the requirement of |any )?(current or future |future |present or future )?(visa |employer |company |immigration |employment )?sponsorship\b`, "i"),
		re(`\bsponsorship (is |will )?(not|n't) (be )?(available|provided|offered|possible|supported)\b|\bsponsorship (is )?unavailable\b`, "i"),
		re(`\bnot (eligible|able|available) for (visa |immigration )?sponsorship\b`, "i"),
		re(`\b(who|that|must|should) (do not|don't|will not|won't|not) (now or in the future |currently )?require\b[^.\n]{0,40}\bsponsorship\b`, "i"),
		re(`\bnot (considering|accepting|able to consider)\b[^.\n]{0,40}\b(require|need)\b[^.\n]{0,30}\bsponsorship\b`, "i"),
	}
	visaYes = []matcher{
		re(`\b(visa|h-?1b|immigration|work permit) (sponsorship|support|assistance|transfers?) (is |are |will be )?(available|provided|offered|possible|supported)\b`, "i"),
		js(`\bwe (can |will |do |are able to |are happy to |also )?(sponsor|offer (visa )?sponsorship|provide (visa )?sponsorship|offer visa support|provide visa support)\b(?! (events?|programs?))`, "i"),
		re(`\b(offer|offers|offering|provide|provides|including|includes)\b[^.\n]{0,30}\b(visa sponsorship|visa support|sponsorship for (a |your )?(work )?visa)\b`, "i"),
		js(`\bopen to sponsoring\b|\bsponsorship (is )?available\b(?!\s*[:?\-–])`, "i"),
	}
	// A form-style line: "Visa sponsorship available: No", "Sponsorship? Yes".
	// The answer must end there: "visa sponsorship - no matter where you are from" is no answer.
	visaLabel       = js(`\b(visa |h-?1b |work |immigration )?sponsorship( is)?( available| offered| provided| possible)? ?[:?\-–] ?(yes|no|not available|not offered|not provided|unavailable|none)(?= ?($|[.,;!)]))`, "i")
	sponsorOrVisa   = re(`sponsor|visa`, "i")
	sponsorshipWord = re(`\bsponsorship\b`, "i")
	endsInQuestion  = re(`\?\s*$`, "")
	askedOfYou      = re(`\b(will|do|would) you\b[^.\n]{0,40}\brequire`, "i")
	butClause       = re(`[,;]? but\b`, "i")
)

// VisaSponsorshipFrom is whether the employer sponsors a work visa ("We sponsor
// visas" / "unable to sponsor"), read anywhere in the text. Both, or neither: "".
func VisaSponsorshipFrom(text string) job.VisaSponsorship {
	yes, no := false, false
	// "Must be eligible to work in Canada. We do not offer sponsorship.": the sentence
	// before gives a bare "sponsorship" its meaning.
	lastHadContext := false
	for _, s := range sentences(text) {
		context := visaContext.MatchString(s)
		contextBefore := lastHadContext
		lastHadContext = context
		// A form line ("Sponsorship: None") is its own context.
		if m := visaLabel.submatch(s); m != nil && m[4] != "" {
			if strings.ToLower(m[4]) == "yes" {
				yes = true
			} else {
				no = true
			}
			continue
		}
		if !sponsorOrVisa.MatchString(s) || !(context || (contextBefore && sponsorshipWord.MatchString(s))) {
			continue
		}
		// A question to the applicant ("Will you require sponsorship?") says nothing about the employer.
		if endsInQuestion.MatchString(s) || askedOfYou.MatchString(s) {
			continue
		}
		// "We can't offer relocation, but we do sponsor visas": each side of a "but" on its own.
		for _, clause := range butClause.Split(s, -1) {
			if anyMatch(visaNo, clause) {
				no = true
			} else if anyMatch(visaYes, clause) {
				yes = true
			}
		}
	}
	switch {
	case yes == no:
		return ""
	case yes:
		return job.VisaYes
	default:
		return job.VisaNo
	}
}

// ── requirement lines ───────────────────────────────────────────────────────

// Requirement sections: what the line sits under decides whether it is a must or a plus.
var (
	heading          = re(`^(##\s|.{2,70}:\s*$)`, "")
	preferredHeading = re(`\b(prefer|nice|bonus|plus|desir|ideally|advantage|good to have|extra|stand out|set you apart|wünschenswert|von vorteil|`+
		`schön,? wenn|schön wäre|wäre schön|idealerweise|punkten|atout|idéalement|deseable|sería ideal|seria ideal|se valorará|valorable|`+
		`diferencial|mooi meegenomen)`, "i")
	// "What you'll need", not "What you'll get" / "What you'll do".
	requiredHeading = re(`\b(requir|qualif|must|what you('ll| will)? (need|bring|have|offer)|who you are|you have|you bring|you'?ll need|about you|your profile|ideal (candidate|profile)|(what )?we('re| are) looking for|education|ausbildung|formation|formação|educación|skills|experience|competenc|anforderung|profil|dein profil|ihr profil|requis|requisitos)`, "i")
	// Benefits and perks: "tuition toward a bachelor's degree" there is an offer, not a requirement.
	benefitsHeading = re(`\b(benefits?|perks?|what we (offer|give)|what you('ll| will)? get|we offer|why (join|work)|compensation|rewards?|wir (dir |ihnen |euch )?bieten|das bieten wir|unser angebot|deine vorteile|ihre vorteile|(darauf )?(kannst du dich|können sie sich|darfst du dich|dürfen sie sich) freuen|das erwartet dich bei uns|nous (vous )?offrons|ce que nous offrons|ofrecemos|oferecemos|wat (wij|we) (bieden|jou bieden))`, "i")
	// Words of an offer, not of a job's field ("benefits administration" is HR work): headings catch the rest.
	benefitWords = re(`\b(tuition|reimburse\w*|stipend|scholarships?|education assistance|learning budget|pay for your|toward(s)? (a|an|your))\b`, "i")
	idealHeading = re(`\bideal (candidate|profile)\b`, "i")
)

// The words that make something a plus, not a must. One list for a sentence and for a bracket.
const preferenceWords = `prefer(?:red|ably)?|ideally|is ideal|nice[- ]to[- ]have|(?:is |would be )?a plus|(?:extra )?bonus|desired|desirable|advantageous|(?:is |would be )?an advantage|good to have|would be great|helpful`

var (
	preferred = re(`\b(`+preferenceWords+`)\b`, "i")
	// A line that says it is required: "Bachelor's degree required", "required for this role",
	// "must have". Only as the clause's verdict: not "not required", "as required by clients",
	// "skills required to lead", "clearance required at start", "a required discipline".
	saysRequired = js(`\b(?<!\b(a|an|the|in|of|for|not|any|all|other|as|be) )required(?=\s*($|[.,;:)])| for (this|the) (role|position|job)\b)|\bmust (have|hold|be)\b`, "i")
	// …as the last words: "or related field preferred", "(preferred).", "is a plus".
	endsPreferred = re(`\b(`+preferenceWords+`)\W*$`, "i")
	// A bracket about its own line, not about a detail: "(preferred)", "(desirable)", "(highly
	// preferred but not required)", "(not required, but preferred)", "(Extra bonus)".
	onlyPreference = re(`^\s*(not required,? but )?(highly |strongly |very )?(`+preferenceWords+`|plus|optional)\s*($|but\b|[,;.])`, "i")

	// A heading that was a bold paragraph: "Preferred Qualifications", "QUALIFICATIONS",
	// "Nice to have", "What you'll bring". Short, not a bullet, no numbers, no
	// sentence end, and it opens with a section word ("Experience with Python" is
	// a requirement, not a heading: it names something).
	headingStart     = re(`^(the |your |our |key |basic |minimum |preferred |required |additional |desired |bonus |job |position )?(preferred|nice|bonus|plus|desired|ideal|requirements?|required|qualifications?|must|what (you|we)|who you|about you|you have|you bring|you'?ll|skills|experience|education|competenc|profile|benefits?|perks?|why |compensation|we offer|wir bieten|dein|ihr|anforderung|profil|requis|requisitos|ofrecemos|oferecemos|nous offrons)`, "i")
	headingTail      = re(`[\s:–-]+$`, "")
	bulletStart      = re(`^[-•*·]`, "")
	sentenceMarks    = re(`[\d.!?;,]`, "")
	labelled         = re(`:\s*\S`, "")
	contentStart     = re(`^(experience|education)\s+(\w+ing|as|at|a|an|the)\b`, "i")
	niceToHave       = re(`^(nice|good) to have`, "i")
	linkingWords     = re(`\b(with|in|using|on|for|to)\b`, "i")
	sentenceLabel    = re(`^[-•*·\s]*([^:]{2,40}):\s+\S`, "")
	bracket          = re(`\(([^()]{0,200})\)`, "")
	preferredBracket = js(`\([^()]{0,200}\)(?= ?(is |are )?(highly |strongly )?(preferred|a plus|desired|desirable)\b)`, "i")
	manySpaces       = re(` {2,}`, "")

	// A clause that names something of its own: a degree, a number of years, experience.
	ownItem   = re(`\b(degrees?|bachelor\w*|master\w*|mba|ph\.?d|doctor\w*|diploma|experience|\d+\+? ?(years?|yrs))\b`, "i")
	ownDegree = re(`\b(BS|BA|MS|MA|BSc|MSc)\b`, "")
	orFirst   = re(`^or\b`, "i")
	notNeeded = re(`[,;]?\s*(but )?not (required|essential|mandatory|necessary)\W*$`, "i")
	endParens = re(`\s*\([^()]*\)\W*$`, "")
	orRelated = re(`\bor (an? )?(closely |other )?(related|similar|equivalent|relevant|comparable) (\w+ )?(fields?|disciplines?|areas?|majors?|subjects?|degrees?|programs?|qualifications?|experience)\b`, "i")
	listGoes  = re(`^(or|and|and\/or|etc|other|similar|related)\b`, "i")
)

type section int

const (
	otherSection section = iota
	requiredSection
	preferredSection
	benefitsSection
)

func sectionOf(heading string) section {
	if benefitsHeading.MatchString(heading) {
		return benefitsSection
	}
	// "The Ideal Candidate" is the requirements; "ideally" and "nice to have" are not.
	if preferredHeading.MatchString(heading) && !idealHeading.MatchString(heading) {
		return preferredSection
	}
	if requiredHeading.MatchString(heading) {
		return requiredSection
	}
	return otherSection
}

func isPlainHeading(line string) bool {
	text := headingTail.ReplaceAllString(line, "")
	return text != "" &&
		utf16Len(text) <= 60 &&
		len(strings.Split(text, " ")) <= 6 &&
		!bulletStart.MatchString(text) &&
		!sentenceMarks.MatchString(text) &&
		// "Education: Bachelor's degree" is a labelled line; "Experience leading teams" is content.
		!labelled.MatchString(text) &&
		!contentStart.MatchString(text) &&
		!linkingWords.MatchString(replaceFirst(niceToHave, text, "")) &&
		headingStart.MatchString(text) &&
		sectionOf(text) != otherSection
}

// withoutPreferredClauses is one part of a sentence (between semicolons) without
// its preferred clauses: "Bachelor's degree required, Master's preferred" keeps
// the first clause. A preference that closes a list rules the whole list:
// "Bachelor's degree in Computer Science, Engineering, or related field
// preferred" is all preferred, and so is it with ", CPA required" after it. A
// clause that opens with the word is a detail ("5+ years, ideally in fintech"
// keeps 5), and one that is an item of its own goes alone ("High school
// diploma, trade certificate preferred").
func withoutPreferredClauses(part string) string {
	clauses := splitAfter(part, ',')
	pref := make([]bool, len(clauses))
	first := -1
	for i, c := range clauses {
		pref[i] = preferred.MatchString(c)
		if pref[i] && first < 0 {
			first = i
		}
	}
	keep := func(from int) string {
		var kept []string
		for i := from; i < len(clauses); i++ {
			if !pref[i] {
				kept = append(kept, clauses[i])
			}
		}
		return strings.Join(kept, " ")
	}
	if first < 1 {
		return keep(0)
	}
	// The first preferred clause closes the list before it: the list goes with it, and so does an
	// "or …" that follows ("…, or a related field preferred, or equivalent experience").
	if closesList(clauses[first]) && !saysRequired.MatchString(strings.Join(clauses[:first+1], " ")) {
		from := first + 1
		for from < len(clauses) && orFirst.MatchString(clauses[from]) {
			from++
		}
		return keep(from)
	}
	return keep(0)
}

// closesList says whether a clause is the last item of a list and makes the
// list a preference: "or related field preferred", "…Mathematics or related
// field preferred but not required", "or related field preferred (or
// equivalent experience)", "preferred". Not an item of its own: "trade school
// certificate preferred", "and an MBA preferred", "and SaaS experience is a plus".
func closesList(clause string) bool {
	tail := replaceFirst(endParens, replaceFirst(notNeeded, clause, ""), "")
	// "or related field", "or equivalent experience" close a list; a bare "and"/"or" does only
	// when what follows names nothing of its own ("or MS preferred" is its own item).
	// Only before a field-like noun: "CRM or similar tools preferred" is one item, not a list's end.
	continues := orRelated.MatchString(clause) || (listGoes.MatchString(clause) && !ownItem.MatchString(tail) && !ownDegree.MatchString(tail))
	return (continues && (endsPreferred.MatchString(clause) || endsPreferred.MatchString(tail))) || onlyPreference.MatchString(clause)
}

type requirementLine struct {
	text                         string
	required, preferred, benefit bool
}

// requirementLines are each sentence with whether its section reads as requirements, or as nice-to-haves.
func requirementLines(text string) []requirementLine {
	var out []requirementLine
	sec := otherSection
	for _, raw := range newlines.Split(PlainSpaces(text), -1) {
		line := jsTrim(raw)
		if heading.MatchString(line) || isPlainHeading(line) {
			sec = sectionOf(line)
			continue
		}
		for _, s := range SplitSentences(line) {
			// "Requirements: Master's degree…", "Benefits: tuition…": a label rules its own sentence only.
			own := otherSection
			if m := sentenceLabel.FindStringSubmatch(s); m != nil {
				own = sectionOf(m[1])
			}
			// A label may only make its sentence less binding, or place one outside any section:
			// "Experience: 5+ years" under "Nice to have" stays nice-to-have.
			here := sec
			if own == preferredSection || own == benefitsSection || (sec == otherSection && own != otherSection) {
				here = own
			}
			// "Bachelor's degree required, Master's preferred": the preferred clause goes, the rest stays.
			// So does a bracket that names a preference ("required (MBA preferred)"); a bracket that
			// is only the word ("Bachelor's degree (preferred)") makes its clause preferred.
			kept := bracket.ReplaceAllStringFunc(s, func(all string) string {
				inner := all[1 : len(all)-1]
				if preferred.MatchString(inner) && !onlyPreference.MatchString(inner) {
					return ""
				}
				return all
			})
			// "advanced degree (MS, MPH, PhD) preferred": the list belongs to the preferred clause.
			kept = preferredBracket.replaceAll(kept, "")
			kept = manySpaces.ReplaceAllString(kept, " ")
			parts := splitAfter(kept, ';')
			for i, p := range parts {
				parts[i] = withoutPreferredClauses(p)
			}
			kept = jsTrim(strings.Join(parts, " "))
			// The line's own "required" beats its section's title: "Bachelor's degree required" under "Desired Qualifications".
			if here == preferredSection && own != preferredSection && saysRequired.MatchString(kept) {
				here = requiredSection
			}
			out = append(out, requirementLine{
				text:      kept,
				required:  here == requiredSection,
				preferred: here == preferredSection || kept == "",
				benefit:   here == benefitsSection || benefitWords.MatchString(s),
			})
		}
	}
	return out
}

// ── years of experience ─────────────────────────────────────────────────────

var numberWords = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "twelve": 12, "fifteen": 15,
}

// A number, maybe "(5)" after a word, maybe "+". Each optional part starts with a
// literal, so no two quantifiers can share the same whitespace (no backtracking blow-up).
const num = `(\d{1,2}|one|two|three|four|five|six|seven|eight|nine|ten|twelve|fifteen)(?: ?\(\d{1,2}\))?(?: ?\+)?`

var (
	// "3+ years", "2-4 years", "at least 5 years", "minimum of 2 yrs", "5 Jahre", "3 ans", "2 años", "3 anos".
	yearsRe = js(`(?<![\d.,$€£%])\b`+num+` ?(?:(?:-|–|to) ?`+num+` ?)?(?:years?|yrs?|jahre[n]?|ans|años|anos)\b(?!['’]?[- ]?(old|of age|degree|college|university|program|bachelor|warranty|contract|commitment|ago)|['’]? (or|and) (older|over|above|up)| minimum age| running| in a row|(?: of)? (?:\w+ )?(?:employment|address) history|(?: of)? (?:\w+ ){0,2}residen(?:cy|ce)| clean| fixed[- ]term|(?: of)? (?:college|university|high school|post-secondary)(?! (?:teaching|recruiting|admissions|coaching|athletics|\w+ experience|experience)\b))`, "i")
	// Under a requirements heading, years of a kind of work are experience without the word:
	// "3+ years of Android development", "15+ years in construction project management".
	yearsOfWork    = re(`\b(years?|yrs)['’]?\+? (of|in|as|with|working|developing|building|leading|managing|hands-on|professional|relevant|related|progressive)\b`, "i")
	experienceWord = re(`\b(experience|exp\b|experienced|berufserfahrung|erfahrung|expérience|experiencia|experiência|esperienza|working (in|as|with)|background in|track record)`, "i")
	// The company talking about itself: "founded 10 years ago", "we have 20 years of experience".
	aboutCompany = re(`\b(we|we've|we're|our (company|team|firm|founders?|history|clients?)|founded|established|in business|ago|for (over|more than|nearly|almost)|has been|have been|backed by|celebrating|boasts?|legacy|history of|(company|firm|organi[sz]ation|business|agency|brand|leader) with|(unternehmen|firma) mit|unser unternehmen|gegr[üu]ndet|seit (über |mehr als |fast )?\d+|wir (sind|blicken)|(unternehmen|firma|gruppe)\b.{0,60}\bmit (über|mehr als|fast) \d+|(entreprise|soci[ée]t[ée]|groupe|empresa|grupo)\b.{0,60}\b(avec|con|com) (plus de|más de|mais de) \d+|(entreprise|soci[ée]t[ée]) (de|avec|fond[ée]e)|fond[ée]e? en|depuis (plus de )?\d+|nous sommes|empresa (con|l[íi]der)|fundad[ao] en|desde hace|somos una?|opgericht|wij zijn een)\b`, "i")
	// Back in only when the line plainly asks it of the applicant ("your career" does not).
	aboutCandidate = re(`\b(we (require|need|expect|ask for)|you have|you bring|you'?ll need|you need|you must|candidates?|applicants?|someone|looking for|seeking|required|requirement|must|minimum|at least|du (hast|bringst|verfügst)|sie (haben|bringen|verfügen)|mindestens|vous (avez|poss[ée]dez)|au moins|tienes|cuentas con|requisito|m[íi]nimo|je hebt|minimaal)\b`, "i")
	// "With over 15 years of experience in logistics, Acme…": the years after a bare "with" are the company's.
	// Who "with" is about is in the words just before it: "someone with", "a senior engineer with"
	// (the applicant), not "mentored by senior engineers with" (other people).
	// A "with" opening the sentence has no one before it: "With over 15 years…, Acme is a leader".
	withBefore          = re(`(?:^|[\s,])((?:[^\s,]+ ){0,4})with (?:(?:over|more than|nearly|almost|about) )?$`, "i")
	applicantBeforeWith = re(`\b(someone|somebody|candidates?|applicants?|individuals?|person|professionals?|you|yourself|degree|diploma|required)\s*$|\b(an?|the ideal)\s+([\w-]+\s+){0,2}[\w-]+\s*$`, "i")
	// Pay bands by experience ("0-2 years $50k, 3-5 years $70k") are pay, not a requirement.
	// Needs an amount: "5+ years of compensation experience" is a requirement about pay work.
	payLine      = re(`[$€£₹] ?\d|\d ?(k|usd|eur|gbp)\b|\d ?(\/ ?(hr|hour)|per hour)\b`, "i")
	ceilingWord  = re(`\b(less than|under|up to|no more than)\s*$`, "i")
	orWord       = re(`\bor\b`, "i")
	requiredWord = re(`\b(required|minimum|at least|must)\b`, "i")
)

func yearsValue(s string) int {
	if n, ok := numberWords[strings.ToLower(s)]; ok {
		return n
	}
	n, _ := strconv.Atoi(s)
	return n
}

// experienceYears is the fewest years of experience the posting asks for,
// or nil. Only a number tied to experience counts ("3+ years of experience",
// not "a 4-year degree" or "founded 10 years ago"); nice-to-have lines don't.
// Requirement sections win over the rest. Several numbers: "5 years or 3 with
// a Master's" → 3; a main line followed by smaller ones ("5+ years…", "2+
// years with React") → the first; anything else is unclear, so unknown.
func experienceYears(lines []requirementLine) *int {
	type finding struct {
		years    int
		required bool
	}
	var found []finding
	for _, line := range lines {
		aboutWork := experienceWord.MatchString(line.text) || (line.required && yearsOfWork.MatchString(line.text))
		if line.preferred || line.benefit || !aboutWork || payLine.MatchString(line.text) {
			continue
		}
		if aboutCompany.MatchString(line.text) && !aboutCandidate.MatchString(line.text) {
			continue
		}
		rs := []rune(line.text)
		var kept []int // rune index of each match
		var values []int
		for _, m := range yearsRe.all(rs) {
			// Only the words just before the number matter; a bounded window keeps long lines linear.
			before := string(rs[unitsBack(rs, m.Index, 80):m.Index])
			// "less than 1 year" is a ceiling, not a requirement.
			if ceilingWord.MatchString(before) {
				continue
			}
			if w := withBefore.FindStringSubmatch(before); w != nil && !applicantBeforeWith.MatchString(w[1]) {
				continue
			}
			kept = append(kept, m.Index)
			values = append(values, yearsValue(m.GroupByNumber(1).String()))
		}
		if len(values) == 0 {
			continue
		}
		over := false
		for _, v := range values {
			over = over || v > 20
		}
		if over {
			continue
		}
		// "5 years, or 3 with a Master's": the least of the alternatives. Only an
		// "or" between the numbers says that ("6+ years, including 1+ leading…" is 6).
		years := values[0]
		if len(kept) > 1 && orWord.MatchString(string(rs[kept[0]:kept[len(kept)-1]])) {
			for _, v := range values {
				years = min(years, v)
			}
		}
		found = append(found, finding{years, line.required || requiredWord.MatchString(line.text)})
	}
	var pool []finding
	for _, f := range found {
		if f.required {
			pool = append(pool, f)
		}
	}
	if len(pool) == 0 {
		pool = found
	}
	if len(pool) == 0 {
		return nil
	}
	first := pool[0].years
	for _, f := range pool {
		if f.years > first {
			return nil
		}
	}
	return &first
}

// ── schooling ───────────────────────────────────────────────────────────────

type educationRule struct {
	re    matcher
	level job.EducationLevel
}

// Words in any case; abbreviations as written ("BA" is also a business analyst, "MS" a company).
var educationRules = []educationRule{
	{re(`\b(high school|secondary school) (diploma|degree|education|graduate|certificate)\b|\bAbitur\b`, "i"), job.HighSchool},
	{re(`\bGED\b|\bA[- ]Levels?\b`, ""), job.HighSchool},
	{re(`\b(bachelor['’]?s?|undergraduate degree|college degree|university degree|(4|four)[- ]year (college |university )?degree|licenciatura)\b`, "i"), job.Bachelor},
	// Dotted forms end with (?!\w), not \b: there is no word boundary between "." and a space.
	{js(`\b(B\.S\.?|B\.A\.?|B\.Sc\.?|BSc|BEng|B\.Eng\.?|B\.Tech\.?|BTech)(?!\w)|\b(BS|BA)(?= ?(\/|,|or\b|in\b|[Dd]egree))`, ""), job.Bachelor},
	{js(`\bmasters?['’]?s? (degree|in)\b|\bmasters?['’]?s?(?=\s*(\/|,|or\b|and\/or\b|\())|\bmasters? of (science|arts|business|engineering|public|social|fine|education|laws|computer)|\bmaestría\b|\bmestrado\b`, "i"), job.Master},
	{js(`\b(MBA|M\.S\.?|M\.Sc\.?|MSc|M\.A\.|M\.Eng\.?|MEng)(?!\w)|\bMS(?= ?(\/|,|or\b|in\b|[Dd]egree))|\bMA(?= (in\b|[Dd]egree))`, ""), job.Master},
	{re(`\b(doctorate|doctoral degree|doctor of philosophy)\b`, "i"), job.Doctorate},
	{js(`\bPh\.?D\.?(?!\w)`, ""), job.Doctorate},
}

var (
	// Outside a requirements section a line must say it is required; the word "degree" alone does not.
	degreeContext = re(`\b(required|requires|requirement|must|minimum|or equivalent|equivalent|or higher|qualifications?|you have|you hold|abgeschlossene?s?|requis|requerid[oa]|necessári[oa])\b`, "i")
	// …or name the degree as one: "a degree", "Master's in Finance", "MS or PhD".
	degreeAsked = re(`\b(degree|diploma|abschluss|diplôme)\b|\b(ph\.?d|doctorate|mba|m\.?sc?|b\.?sc?|bachelor['’]?s?|masters?['’]?s?)\.? ?(in|or|\/|,|\()`, "i")
	// …or be a bullet that is the degree itself: "- Bachelor's degree in Computer Science".
	degreeBullet = js(`^[-•*·\s]*(an? )?(high school|bachelor|master|ph\.?d|doctorate|doctoral|b\.?s\.?c?|b\.?a\.?|m\.?s\.?c?|[bm]\.?eng\.?|mba|undergraduate|university|college|graduate)(?!\w)`, "i")
	// Being studied for, waived, or the company's own story ("leading PhD programs", "our founders hold MBAs").
	notARequirement = re(`\b(pursuing|enrolled|working towards|currently studying|enrollment|(bs|ms|ph\.?d) program\b|(current|enrolled|university|college|graduate) students?|students? (pursuing|enrolled|in their)|no degree|not required|not necessary|not needed|without a degree|regardless of|programs|alumni|founders?|founded|interns?|our (ceo|cto|team))\b`, "i")
	// A title, not a degree: "Certified Scrum Master", "Product Master".
	masterTitle = re(`\b(scrum|product|data|quiz|web|master|vendor|customer|supplier|material|item|test|build|grand|quarter|task|post|head|game|yard|station) masters?\b`, "i")
	associate   = js(`\bassociate['’]?s? (degree|of|or)\b|\bA\.A\.S?\b|\b(2|two)[- ]year (college |university )?degree\b|(?<!school )\bdiploma (or|\/) bachelor|\b([123]|one|two|three) years? of (college|university|post-secondary)\b(?! (teaching|recruiting|admissions|coaching|\w+ experience))|\b(college|technical|polytechnic|trade|vocational) diploma\b`, "i")
)

// Short credentials, read only on a line that already names a degree we know: "BS Computer
// Science or MS … or Ph.D." asks for a bachelor's, "PhD or PsyD" for a doctorate. An RN can
// be a two-year degree, so a line that names one next to a degree we know makes the
// whole posting's level unknown ("unclear").
var credentialLevel = map[string]job.EducationLevel{
	"BS": job.Bachelor, "BA": job.Bachelor, "BSc": job.Bachelor, "BSN": job.Bachelor, "BBA": job.Bachelor, "BDS": job.Bachelor,
	"MS": job.Master, "MA": job.Master, "MSc": job.Master, "MSN": job.Master, "MPH": job.Master, "MFA": job.Master, "MPA": job.Master, "MSW": job.Master, "LLM": job.Master, "MBA": job.Master, "PA": job.Master, "NP": job.Master,
	"MD": job.Doctorate, "PharmD": job.Doctorate, "DVM": job.Doctorate, "DDS": job.Doctorate, "DMD": job.Doctorate, "PsyD": job.Doctorate, "EdD": job.Doctorate, "JD": job.Doctorate, "DNP": job.Doctorate,
	"RN": "unclear",
}

// The credentials in the TypeScript list's order (it decides which of two at one spot matches).
var credential = js(`\b(BS|BA|BSc|BSN|BBA|BDS|MS|MA|MSc|MSN|MPH|MFA|MPA|MSW|LLM|MBA|PA|NP|MD|PharmD|DVM|DDS|DMD|PsyD|EdD|JD|DNP|RN)\b(?! ?(Office|Excel|Word|Teams|SQL|Project|Access|PowerPoint|Outlook|Dynamics|Azure|Visio|365|licen[sc]))`, "")

var levelOrder = []job.EducationLevel{job.HighSchool, job.Bachelor, job.Master, job.Doctorate}

// education is the least schooling the posting requires, read from the
// whole text (the requirements are rarely in the first lines), or "". "Bachelor's
// or equivalent experience" still counts as bachelor; a degree that is
// preferred, a plus, being studied for, or "not required" doesn't count at all.
func education(lines []requirementLine) job.EducationLevel {
	var levels []job.EducationLevel
	associateAsked, unclear := false, false
	for _, line := range lines {
		if line.preferred || line.benefit {
			continue
		}
		if !line.required && !degreeContext.MatchString(line.text) && !degreeBullet.MatchString(line.text) {
			continue
		}
		if notARequirement.MatchString(line.text) {
			continue
		}
		text := masterTitle.ReplaceAllString(line.text, "")
		// In a requirements section the degree must be what is asked, not other people: "alongside PhD scientists".
		if line.required && !degreeContext.MatchString(text) && !degreeBullet.MatchString(text) && !degreeAsked.MatchString(text) {
			continue
		}
		var here []job.EducationLevel
		for _, r := range educationRules {
			if r.re.MatchString(text) {
				here = append(here, r.level)
			}
		}
		if len(here) > 0 {
			for _, m := range credential.all([]rune(text)) {
				level := credentialLevel[m.GroupByNumber(1).String()]
				if level == "unclear" {
					unclear = true
				} else {
					here = append(here, level)
				}
			}
		}
		levels = append(levels, here...)
		if associate.MatchString(line.text) {
			associateAsked = true
		}
	}
	var least job.EducationLevel
	for _, l := range levelOrder {
		if has(levels, l) {
			least = l
			break
		}
	}
	// "Associate or bachelor's degree" (or "Diploma or Bachelor's", "College diploma") asks for less than a bachelor's, a level we don't have.
	if unclear || (associateAsked && least != job.HighSchool) {
		return ""
	}
	return least
}
