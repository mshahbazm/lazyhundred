package rules

// Fills the fields an ATS usually leaves inside the description text: job
// type, pay, hours, remote, who can apply, category, seniority, language,
// visa sponsorship, years of experience, schooling, skills, spoken languages.
//
// Rules only, no AI: each rule matches plain, common phrasings and returns
// the zero value when unsure. Values the ATS gave are never overwritten.
//
// The rules were tuned as JavaScript regular expressions. Go's regexp (RE2)
// runs every pattern without look-arounds; the rest run on regexp2 in
// ECMAScript mode, which keeps JavaScript's meaning of \b, \w, \d and \s.

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/dlclark/regexp2"

	"app/crawl/job"
)

// Enrich fills what the posting's text says and its ATS left empty.
func Enrich(p job.Posting) job.Posting {
	// The top of a posting is where type, pay and hours are stated; the bottom is
	// boilerplate (EEO statements, "we also hire part-time…") that misleads rules.
	// Visa, experience and schooling sit in the requirements and the closing
	// lines, so those rules read the whole text and judge each line's context.
	// The rules read a copy with every whitespace run made one space (the stored text is untouched).
	title := PlainSpaces(p.Title)
	description := PlainSpaces(p.Description)
	top := firstUnits(description, 2500)
	head := title + "\n" + top
	rest := description[len(top):]

	if p.WorkplaceType == "" {
		p.WorkplaceType = WorkplaceFrom(title, head, p.JobLocation, rest)
	}
	if len(p.EmploymentType) == 0 {
		p.EmploymentType = EmploymentTypeFrom(head)
	}
	if p.BaseSalary == nil {
		p.BaseSalary = SalaryFrom(head, p.Countries())
	}
	if p.WorkHours == "" {
		p.WorkHours = HoursFrom(head)
	}
	if len(p.ApplicantLocationRequirements) == 0 {
		p.ApplicantLocationRequirements = ApplicantLocationsFrom(head, p.JobLocation, p.WorkplaceType)
	}
	// The job's own parts (duties, requirements), without the company's blurb, benefits and legal text.
	sections := Sections(description, p.HiringOrganization.Name)
	jobText := linesOf(sections, p.HiringOrganization.Name)
	if p.Category == "" {
		p.Category = CategoryFrom(title, p.OccupationalCategory, partsOf(jobText))
	}
	if p.Language == "" {
		p.Language = LanguageOf(title + "\n" + description)
	}
	if p.VisaSponsorship == "" {
		p.VisaSponsorship = VisaSponsorshipFrom(description)
	}
	if p.ExperienceYears == nil || p.EducationLevel == "" {
		// Experience and schooling read the same lines: read them once.
		lines := requirementLines(description)
		if p.ExperienceYears == nil {
			p.ExperienceYears = experienceYears(lines)
		}
		if p.EducationLevel == "" {
			p.EducationLevel = education(lines)
		}
	}
	if len(p.Skills) == 0 {
		p.Skills = skillsIn(jobText, p.HiringOrganization.Name)
	}
	if len(p.RequiredLanguages) == 0 && len(p.PreferredLanguages) == 0 {
		p.RequiredLanguages, p.PreferredLanguages = spokenLanguagesIn(jobText, sections, p.Language)
	}
	// After experience: the years asked for are the level's last evidence.
	if p.Seniority == "" {
		p.Seniority = SeniorityFrom(title, head, p.ExperienceYears)
	}
	return p
}

// PlainSpaces makes every run of spaces, tabs, \r and Unicode spaces (U+2003…)
// one space, newlines kept. Besides tidier matching, it keeps a long
// whitespace run from making any rule backtrack.
func PlainSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inRun := false
	for _, r := range s {
		if r != '\n' && isJSSpace(r) {
			if !inRun {
				b.WriteByte(' ')
				inRun = true
			}
			continue
		}
		inRun = false
		b.WriteRune(r)
	}
	return b.String()
}

// plainPlace is a place's text on one line with single spaces, before any rule splits it.
func plainPlace(p job.Place) job.Place {
	return job.Place{AddressLocality: oneLine(p.AddressLocality), AddressRegion: oneLine(p.AddressRegion), AddressCountry: oneLine(p.AddressCountry)}
}

func plainPlaces(places []job.Place) []job.Place {
	out := make([]job.Place, len(places))
	for i, p := range places {
		out[i] = plainPlace(p)
	}
	return out
}

// oneLine is s with every whitespace run one space, trimmed (JavaScript's \s and trim).
func oneLine(s string) string {
	var b strings.Builder
	inRun := false
	for _, r := range s {
		if isJSSpace(r) {
			if !inRun {
				b.WriteByte(' ')
				inRun = true
			}
			continue
		}
		inRun = false
		b.WriteRune(r)
	}
	return jsTrim(b.String())
}

// ── JavaScript string and regex semantics ──────────────────────────────────

// isJSSpace is JavaScript's \s (and what trim removes).
func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func jsTrim(s string) string { return strings.TrimFunc(s, isJSSpace) }

// jsLower is JavaScript's toLowerCase where it differs from Go's for text we see ("İ" → "i̇").
func jsLower(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "İ", "i̇"))
}

// utf16Len is s's length as JavaScript counts it.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += runeUnits(r)
	}
	return n
}

func runeUnits(r rune) int {
	if r > 0xffff {
		return 2
	}
	return 1
}

// unitsBack is where JavaScript's slice(end - n, end) starts, as an index into rs (a half pair dropped).
func unitsBack(rs []rune, end, n int) int {
	i := end
	for i > 0 && n-runeUnits(rs[i-1]) >= 0 {
		n -= runeUnits(rs[i-1])
		i--
	}
	return i
}

// unitsForward is where JavaScript's slice(start, start + n) ends, as an index into rs (a half pair dropped).
func unitsForward(rs []rune, start, n int) int {
	i := start
	for i < len(rs) && n-runeUnits(rs[i]) >= 0 {
		n -= runeUnits(rs[i])
		i++
	}
	return i
}

// matcher is what a rule table holds: an RE2 pattern or a regexp2 one.
type matcher interface{ MatchString(string) bool }

// re compiles a pattern without look-arounds on Go's regexp; flags are JavaScript's (i, m).
func re(pattern, flags string) *regexp.Regexp {
	if flags != "" {
		pattern = "(?" + flags + ")" + pattern
	}
	return regexp.MustCompile(pattern)
}

// jsRegexp is a pattern with look-arounds, run as JavaScript runs it.
type jsRegexp struct{ re *regexp2.Regexp }

func js(pattern, flags string) *jsRegexp {
	opts := regexp2.RegexOptions(regexp2.ECMAScript)
	if strings.Contains(flags, "i") {
		opts |= regexp2.IgnoreCase
	}
	if strings.Contains(flags, "m") {
		opts |= regexp2.Multiline
	}
	return &jsRegexp{regexp2.MustCompile(pattern, opts)}
}

func (r *jsRegexp) MatchString(s string) bool {
	ok, _ := r.re.MatchString(s)
	return ok
}

// submatch is JavaScript's exec: the match and its groups ("" for a group that took no part), or nil.
func (r *jsRegexp) submatch(s string) []string {
	m, _ := r.re.FindStringMatch(s)
	if m == nil {
		return nil
	}
	return groupsOf(m)
}

func groupsOf(m *regexp2.Match) []string {
	gs := m.Groups()
	out := make([]string, len(gs))
	for i := range gs {
		if len(gs[i].Captures) > 0 {
			out[i] = gs[i].String()
		}
	}
	return out
}

// all is JavaScript's matchAll: every match, over s as runes (Index and Length count runes).
func (r *jsRegexp) all(rs []rune) []*regexp2.Match {
	var out []*regexp2.Match
	m, _ := r.re.FindRunesMatch(rs)
	for m != nil {
		out = append(out, m)
		m, _ = r.re.FindNextMatch(m)
	}
	return out
}

// replaceAll is JavaScript's replace with the g flag and a plain string.
func (r *jsRegexp) replaceAll(s, with string) string {
	out, err := r.re.Replace(s, with, -1, -1)
	if err != nil {
		return s
	}
	return out
}

// splitAfter is JavaScript's split(/(?<=sep)\s*/): cut after each sep, dropping the spaces that follow.
func splitAfter(s string, sep byte) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] != sep || i+1 >= len(s) {
			continue
		}
		j := i + 1
		for j < len(s) {
			r, w := utf8.DecodeRuneInString(s[j:])
			if !isJSSpace(r) {
				break
			}
			j += w
		}
		out = append(out, s[start:i+1])
		start = j
		i = j - 1
	}
	return append(out, s[start:])
}

func anyMatch(ms []matcher, s string) bool {
	for _, m := range ms {
		if m.MatchString(s) {
			return true
		}
	}
	return false
}

func has[T comparable](list []T, v T) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// appendNew appends the values list doesn't have yet (a JavaScript Set's insertion order).
func appendNew[T comparable](list []T, vs ...T) []T {
	for _, v := range vs {
		if !has(list, v) {
			list = append(list, v)
		}
	}
	return list
}
