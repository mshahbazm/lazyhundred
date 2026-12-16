package rules

import "strings"

// ── sections: what each part of a posting is about ──────────────────────────
//
// A posting is cut at its headings ("## What you'll do", "Requirements:",
// "**Dein Profil**") and each part is named by its heading. Text before the
// first heading, or under a heading we can't place, is sorted line by line:
// requirement-like lines are requirements, legal lines legal, the rest duties.
// The rules that read one part (skills, the job's core text) use this; the
// requirement rules keep their own walk, which also weighs each sentence.

// SectionKind is what a part of a posting is about.
type SectionKind string

const (
	DutiesSection       SectionKind = "duties"
	RequirementsSection SectionKind = "requirements"
	PreferredSection    SectionKind = "preferred"
	BenefitsSection     SectionKind = "benefits"
	CompanySection      SectionKind = "company"
	LegalSection        SectionKind = "legal"
	ProcessSection      SectionKind = "process"
	// UnplacedSection is text before any heading or under one we can't name.
	UnplacedSection SectionKind = "unplaced"
)

// Section is one part of a posting: its heading ("" before the first) and its lines.
type Section struct {
	Kind    SectionKind
	Heading string
	Lines   []string
}

var (
	boldHeading = re(`^\*\*([^*]{2,80})\*\*:?$`, "")
	mdHeading   = re(`^#{1,6}\s+(.+?)\s*:?$`, "")
	colonLine   = re(`^([^.!?\n]{2,70}):$`, "")

	// Heading words per kind, most specific first (legal before company: "About our
	// Equal Opportunity policy"; benefits before requirements: "What you'll get").
	legalHeading   = re(`\b(equal (employment|opportunit)|eeo|diversity|inclusion|accommodation|disclaimer|legal|e-verify|pay transparency|fraud|privacy|notices?|chancengleich|datenschutz)`, "i")
	processHeading = re(`\b(interview|hiring process|recruit(ing|ment) process|application process|what happens (next|after)|how to apply|apply now|next steps|bewerbungsprozess|ablauf|processus de recrutement|proceso de selección)`, "i")
	dutiesHeading  = re(`\b(responsib|duties|what you('ll| will)? (do|own|be doing|work on|achieve)|the (role|job|position|opportunity)|this role|about the (role|job|position)|role (overview|summary|description)|job (description|summary|purpose)|position (summary|overview)|day[- ]to[- ]day|typical day|in this role|your (role|mission|impact|tasks|day|responsibilities)|key (tasks|accountabilities|outcomes)|success looks like|deine (position|aufgaben|rolle|mission)|ihre aufgaben|stellenbeschreibung|aufgaben|vos missions|missions?|tes missions|responsabilit|funciones|atividades|arbetsuppgifter|om tjänsten|om rollen|jouw (rol|taken)|taken|wat ga je doen)`, "i")
	companyHeading = re(`\b(about (us|the company|the team|our)|who we are|our (company|story|mission|team|values|culture)|company (description|overview|profile)|unternehmensbeschreibung|über uns|wer wir sind|qui sommes|à propos|sobre (nós|nosotros)|om oss|over ons|wie (wij|zijn wij)|how we.?re different|come work with us|why we exist|additional information|zusätzliche informationen)`, "i")

	// Lines that read as a requirement wherever they sit.
	requirementLike = re(`\b(\d+\+?\s*(years?|yrs|jahre|ans|años|anos|år|jaar)|experience (with|in|as)|degree|bachelor|master'?s|proficien|fluent|knowledge of|familiar(ity)? with|ability to|erfahrung|kenntnisse|ausbildung|studium|expérience|diplôme|experiencia|experiência)`, "i")
	// Legal lines that turn up without a heading.
	legalLine = re(`\b(equal opportunity|protected veteran|race, colou?r|sexual orientation|reasonable accommodation|e-verify|without regard to|gender identity)`, "i")
	// A company line that is about this job after all: "Acme is looking for a…".
	hiringLine = re(`\b(looking for|seeking|hiring|searching for|recruiting|sucht|recherche|busca|procura|zoekt)\b`, "i")
	// The company talking about itself without a heading: its customers, partners
	// and backers are names of other companies, never what the job asks for
	// ("Our customers include Canva, Fortinet and Snowflake").
	companyLine = re(`\b((our|their) (customers|clients|partners|investors|backers) (include|including|are|range|span|such as|like)\b|(customers|clients|partners|investors|brands) (include|including|like|such as)|trusted by|teamed up with|partnered with|in partnership with|backed by|our client (is|was)\b|unser (kunde|mandant) (ist|z[äa]hlt))`, "i")
)

// headingKind names a heading. The employer's own name in it ("About Ramp",
// "1KOMMA5°") makes it the company part.
func headingKind(h, employer string) SectionKind {
	if word := firstWord(employer); len(word) > 2 && strings.Contains(strings.ToLower(h), word) {
		return CompanySection
	}
	switch {
	case legalHeading.MatchString(h):
		return LegalSection
	case processHeading.MatchString(h):
		return ProcessSection
	case benefitsHeading.MatchString(h):
		return BenefitsSection
	case preferredHeading.MatchString(h) && !idealHeading.MatchString(h):
		return PreferredSection
	case requiredHeading.MatchString(h):
		return RequirementsSection
	case dutiesHeading.MatchString(h):
		return DutiesSection
	case companyHeading.MatchString(h):
		return CompanySection
	}
	return UnplacedSection
}

// aboutEmployer says whether a line is the company talking about itself: its
// customers or backers, or a line opening with its own name ("Chainguard is
// the trusted source…"). A line that asks something of the applicant stays.
func aboutEmployer(line, employer string) bool {
	if requirementLike.MatchString(line) {
		return false
	}
	if companyLine.MatchString(line) {
		return true
	}
	// A name's first word that is an everyday word ("The Home Depot") says nothing.
	word := firstWord(employer)
	if len(word) < 4 || everydayWords[word] {
		return false
	}
	lower := strings.ToLower(line)
	return strings.HasPrefix(lower, word) && !strings.HasPrefix(lower[len(word):], ".") && !hiringLine.MatchString(line)
}

// everydayWords open sentences as often as they open company names.
var everydayWords = map[string]bool{"this": true, "that": true, "your": true, "with": true, "from": true, "about": true, "join": true, "help": true, "work": true, "team": true, "global": true, "first": true, "united": true, "national": true, "american": true, "general": true, "international": true, "all": true, "every": true}

func firstWord(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if i := strings.IndexAny(name, " ,.-"); i > 0 {
		return name[:i]
	}
	return name
}

// headingOf is the heading text when the line is one: a markdown heading, a
// bold line, a short line ending in a colon, or a bold-paragraph heading the
// requirement rules know.
func headingOf(line string) (string, bool) {
	if m := mdHeading.FindStringSubmatch(line); m != nil {
		return strings.Trim(m[1], "*: "), true
	}
	if m := boldHeading.FindStringSubmatch(line); m != nil {
		return strings.Trim(m[1], "*: "), true
	}
	if m := colonLine.FindStringSubmatch(line); m != nil && !bulletStart.MatchString(line) {
		return strings.Trim(m[1], "*: "), true
	}
	if isPlainHeading(line) {
		return headingTail.ReplaceAllString(line, ""), true
	}
	return "", false
}

// Sections cuts a posting into its parts, in order. Empty parts are left out.
func Sections(description, employer string) []Section {
	var out []Section
	cur := Section{Kind: UnplacedSection}
	flush := func() {
		if len(cur.Lines) > 0 {
			out = append(out, cur)
		}
	}
	for _, raw := range newlines.Split(PlainSpaces(description), -1) {
		line := jsTrim(raw)
		if line == "" {
			continue
		}
		if h, ok := headingOf(line); ok {
			flush()
			cur = Section{Kind: headingKind(h, employer), Heading: h}
			continue
		}
		cur.Lines = append(cur.Lines, line)
	}
	flush()
	return out
}

// JobParts is what the job itself is: its duties and what it asks for, with the
// company's blurb, benefits, legal text and hiring process left out. Lines under
// no named heading are sorted one by one.
type JobParts struct {
	Duties       []string
	Requirements []string
	Preferred    []string
}

// PartsOf reads a posting's job parts.
func PartsOf(description, employer string) JobParts { return partsOf(jobLines(description, employer)) }

func partsOf(lines []partLine) JobParts {
	var p JobParts
	for _, l := range lines {
		switch l.kind {
		case DutiesSection:
			p.Duties = append(p.Duties, l.text)
		case RequirementsSection:
			p.Requirements = append(p.Requirements, l.text)
		case PreferredSection:
			p.Preferred = append(p.Preferred, l.text)
		}
	}
	return p
}

// partLine is one line of the job's own parts: duties, requirements or preferred.
type partLine struct {
	kind SectionKind
	text string
}

// jobLines are the lines of the job's own parts in the posting's order. A line
// under no named heading is sorted on its own: legal text and the company
// talking about itself are left out, requirement-like lines are requirements,
// the rest duties.
func jobLines(description, employer string) []partLine {
	return linesOf(Sections(description, employer), employer)
}

// linesOf is jobLines over a posting's sections, for a caller that reads them too.
func linesOf(sections []Section, employer string) []partLine {
	var out []partLine
	for _, s := range sections {
		for _, l := range s.Lines {
			kind := s.Kind
			if kind == UnplacedSection {
				switch {
				case legalLine.MatchString(l), aboutEmployer(l, employer):
					continue
				case requirementLike.MatchString(l):
					kind = RequirementsSection
				default:
					kind = DutiesSection
				}
			}
			switch kind {
			case DutiesSection, RequirementsSection, PreferredSection:
				out = append(out, partLine{kind, l})
			}
		}
	}
	return out
}

// CoreText is the job in a few hundred words, for the embedding: the title,
// then its duties and requirements, each cut at whole lines to about max
// characters (bullets dropped).
func CoreText(title string, p JobParts, max int) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(title))
	for _, part := range [][]string{p.Duties, append(append([]string{}, p.Requirements...), p.Preferred...)} {
		if s := firstLines(part, max); s != "" {
			b.WriteString("\n")
			b.WriteString(s)
		}
	}
	return b.String()
}

// firstLines joins lines (bullet marks dropped) up to about max characters,
// never cutting a line unless the first alone is longer.
func firstLines(lines []string, max int) string {
	var b strings.Builder
	for _, l := range lines {
		l = strings.TrimSpace(strings.TrimLeft(l, "-•*·◦▪– "))
		if l == "" {
			continue
		}
		if b.Len() > 0 && b.Len()+len(l)+1 > max {
			break
		}
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		if len(l) > max {
			l = cutAtRune(l, max)
		}
		b.WriteString(l)
	}
	return b.String()
}

func cutAtRune(s string, n int) string {
	for n > 0 && n < len(s) && s[n]>>6 == 2 { // a UTF-8 continuation byte
		n--
	}
	return s[:n]
}
