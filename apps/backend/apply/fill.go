package apply

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/text/unicode/norm"

	"app/profile"
)

// The fill rules the extension shares (packages/shared/src/fill.ts): keep the
// two in step while the extension still fills pages itself.

var squashSpace = regexp.MustCompile(`\s+`)

func squash(s string) string {
	return strings.TrimSpace(squashSpace.ReplaceAllString(strings.ToLower(s), " "))
}

// FitOption is the option whose label (else value) matches value, ignoring
// case and spacing, as its exact label; "" when none does. Never a guess.
func FitOption(value string, options []Option) string {
	want := squash(value)
	if want == "" {
		return ""
	}
	for _, o := range options {
		if squash(o.Label) == want {
			return o.Label
		}
	}
	for _, o := range options {
		if squash(o.Value) == want {
			return o.Label
		}
	}
	return ""
}

// ResumeFile and CoverLetterFile tell a file field's purpose by its label.
var (
	ResumeFile      = regexp.MustCompile(`(?i)resume|\bcv\b|curriculum`)
	CoverLetterFile = regexp.MustCompile(`(?i)\b(?:(?:_systemfield_)?cover(?:ing)?[\s_-]*letter(?:[_-]?text)?|motivation[\s_-]*letter|letter\s+of\s+motivation|bewerbungsanschreiben|anschreiben|motivationsschreiben|lettre\s+de\s+motivation|carta\s+de\s+(?:presentaci[oó]n|apresenta[çc][ãa]o|motiva[çc][ãa]o|motivaci[oó]n)|lettera\s+di\s+(?:presentazione|motivazione)|motivatiebrief|sollicitatiebrief|list\s+motywacyjny)\b`)
)

// demographic matches the questions never answered for the person
// (equal-opportunity and personal surveys). Stems match at a word start; short
// words only whole, so "embrace", "manage" and "Latin America" don't.
var demographic = regexp.MustCompile(`(?i)\b(?:gender|transgender|veteran|disabilit|disabled|ethnic|hispanic|lgbt|pronoun|sexual\s+orientation|religio|marital|civil\s+partner|pregnan|maternity|national\s+origin|caste|underrepresented|under-represented|sexuality|year\s+of\s+birth|how\s+old|indigenous|aboriginal|torres\s+strait|first\s+nations|neurodiver|visible\s+minorit|(?:long[-\s]?term|health)\s+condition|caring\s+responsib|socio[-\s]?economic|type\s+of\s+school)|\b(?:races?|racial|sex|age|dob|date\s+of\s+birth|birth\s*date|latin[aox]|latine|belief\s+system|(?:religion|religious)\s+(?:or|and)\s+belief)\b`)

// IsDemographic says whether a question stays with the person by its wording.
func IsDemographic(label string) bool { return demographic.MatchString(label) }

var contextual = regexp.MustCompile(`(?i)\b(why|describe|explain|tell|discuss|example|experience|project|cover\s*letter|motivat|interest|fit|strength|achievement|challenge|supporting\s*statement|personal\s*statement|additional\s*information|anything\s*else|message|background|suitability|qualifications|this\s+(role|position|company)|our\s+(company|team)|what\s+makes|how\s+would)\w*`)

// NeedsContext says whether a question's answer depends on the job ("why
// us?"): a saved answer is reused only for the same job.
func NeedsContext(question string) bool {
	return contextual.MatchString(question) || CoverLetterFile.MatchString(question)
}

var (
	leadingStars  = regexp.MustCompile(`^[\s*]+`)
	trailingMarks = regexp.MustCompile(`[\s*:?.!,;…？：。！]+$`)
)

// NormalizeQuestion is the answer bank's matching key: NFC, lower case,
// spaces collapsed, no leading "*" or trailing punctuation, so "Why us?",
// "why  us" and "Why us: *" are one question.
func NormalizeQuestion(raw string) string {
	s := strings.ToLower(norm.NFC.String(raw))
	s = squashSpace.ReplaceAllString(s, " ")
	s = leadingStars.ReplaceAllString(s, "")
	return trailingMarks.ReplaceAllString(s, "")
}

// knownField is a whole label that names a profile field ("Email", "LinkedIn URL").
var knownField = regexp.MustCompile(`^(first name|given name|last name|family name|surname|full name|name|your name|legal name|email|e-mail|email address|phone|phone number|mobile|mobile number|contact number|github|github url|portfolio|portfolio url|work samples|website|personal site|personal website|blog|url|current city|city|current location|location|country|country of residence|current title|current role|current position|job title|current company|current employer|notice period|time zone|timezone|total years of experience|years of experience|english level|skills|technologies|tech stack)$`)

var labelTail = regexp.MustCompile(`[\s:*]+$`)

type fieldRule struct {
	test  *regexp.Regexp
	value func(p *profile.Profile) string
}

// fieldRules map a known label to the profile; the first match wins.
var fieldRules = []fieldRule{
	{regexp.MustCompile(`(?i)first\s*name|given\s*name`), func(p *profile.Profile) string { return p.Identity.FirstName }},
	{regexp.MustCompile(`(?i)last\s*name|family\s*name|surname`), func(p *profile.Profile) string { return p.Identity.LastName }},
	{regexp.MustCompile(`(?i)full\s*name|^name\b|your\s*name|legal\s*name`), fullName},
	{regexp.MustCompile(`(?i)e-?mail`), func(p *profile.Profile) string { return p.Identity.Email }},
	{regexp.MustCompile(`(?i)phone|mobile|contact\s*number`), func(p *profile.Profile) string { return p.Identity.Phone }},
	{regexp.MustCompile(`(?i)git\s*hub`), func(p *profile.Profile) string { return p.Links.GitHub }},
	{regexp.MustCompile(`(?i)portfolio|work\s*samples`), func(p *profile.Profile) string { return first(p.Links.Portfolio, p.Links.Website) }},
	{regexp.MustCompile(`(?i)website|personal\s*site|blog|url`), func(p *profile.Profile) string { return first(p.Links.Website, p.Links.Portfolio) }},
	{regexp.MustCompile(`(?i)current\s*(city|location)|city\b`), func(p *profile.Profile) string { return first(p.Identity.City, p.Identity.Location) }},
	{regexp.MustCompile(`(?i)country`), func(p *profile.Profile) string { return p.Identity.Country }},
	{regexp.MustCompile(`(?i)location|where.*(based|located|live)`), func(p *profile.Profile) string { return p.Identity.Location }},
	{regexp.MustCompile(`(?i)pronoun`), func(p *profile.Profile) string { return p.Identity.Pronouns }},
	{regexp.MustCompile(`(?i)current\s*(title|role|position)|job\s*title`), func(p *profile.Profile) string { return p.Headline }},
	{regexp.MustCompile(`(?i)current\s*(company|employer)`), currentCompany},
	{regexp.MustCompile(`(?i)notice\s*period|how\s*soon|earliest.*start|start\s*date|available|availability`), func(p *profile.Profile) string {
		switch {
		case p.Facts.NoticeDays == nil:
			return ""
		case *p.Facts.NoticeDays == 0:
			return "Immediately"
		}
		return fmt.Sprintf("%d days", *p.Facts.NoticeDays)
	}},
	{regexp.MustCompile(`(?i)time\s*zone`), func(p *profile.Profile) string { return p.Facts.Timezone }},
	{regexp.MustCompile(`(?i)years?\s*(of)?\s*experience|how\s*long.*(working|experience)`), func(p *profile.Profile) string {
		if p.Facts.YearsOfExperience != "" {
			return p.Facts.YearsOfExperience
		}
		if years := experienceYears(p, time.Now()); years > 0 {
			return fmt.Sprintf("%d", int(years))
		}
		return ""
	}},
	{regexp.MustCompile(`(?i)sponsor(ship)?|visa`), func(p *profile.Profile) string { return p.Facts.NeedsSponsorship }},
	{regexp.MustCompile(`(?i)authori[sz]ed?\s*to\s*work|work\s*authori[sz]ation|legally\s*(able|entitled)`), func(p *profile.Profile) string { return p.Facts.AuthorizedCountries }},
	{regexp.MustCompile(`(?i)relocat`), func(p *profile.Profile) string { return p.Facts.Relocation }},
	{regexp.MustCompile(`(?i)overlap|working\s*hours`), func(p *profile.Profile) string { return p.Facts.HoursOverlap }},
	{regexp.MustCompile(`(?i)english`), func(p *profile.Profile) string { return p.Facts.EnglishLevel }},
	{regexp.MustCompile(`(?i)skills|technologies|tech\s*stack`), func(p *profile.Profile) string {
		names := make([]string, 0, len(p.Skills))
		for _, s := range p.Skills {
			names = append(names, s.Name)
		}
		return strings.Join(names, ", ")
	}},
}

// ProfileValueFor is the profile's value for a field whose whole label names
// a known field; "" otherwise. A keyword inside a longer question is not a
// field, so those are left for the person (or their AI).
func ProfileValueFor(label string, p *profile.Profile) string {
	if value, direct := DirectValue(Question{Label: label}, p); direct {
		return value
	}
	return knownValue(label, p)
}

func knownValue(label string, p *profile.Profile) string {
	direct := labelTail.ReplaceAllString(squash(label), "")
	if !knownField.MatchString(direct) {
		return ""
	}
	for _, rule := range fieldRules {
		if rule.test.MatchString(direct) {
			// A known field the profile has no value for: don't fall through to another rule.
			return strings.TrimSpace(rule.value(p))
		}
	}
	return ""
}

func fullName(p *profile.Profile) string {
	return strings.TrimSpace(strings.Join(nonEmpty(p.Identity.FirstName, p.Identity.LastName), " "))
}

func currentCompany(p *profile.Profile) string {
	if len(p.Work) == 0 {
		return ""
	}
	return p.Work[0].Company
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

func nonEmpty(values ...string) []string {
	var out []string
	for _, v := range values {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// experienceYears adds up the months of the person's jobs, to one decimal.
func experienceYears(p *profile.Profile, now time.Time) float64 {
	months, counted := 0, false
	for _, w := range p.Work {
		if w.StartYear == 0 {
			continue
		}
		counted = true
		startMonth := max(w.StartMonth, 1) - 1
		endYear, endMonth := now.Year(), int(now.Month())-1
		if !w.IsCurrent && w.EndYear != 0 {
			endYear = w.EndYear
			endMonth = 11
			if w.EndMonth != 0 {
				endMonth = w.EndMonth - 1
			}
		}
		months += max(0, (endYear-w.StartYear)*12+(endMonth-startMonth))
	}
	if !counted {
		return 0
	}
	return float64(int(float64(months)/12*10+0.5)) / 10
}
