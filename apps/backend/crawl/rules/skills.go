package rules

// ── skills: the tools, standards, licences and languages a job asks for ─────
//
// Read from a fixed, hand-written dictionary (data/skills.json), never guessed,
// and only from the job's own parts (duties, requirements, nice-to-haves):
// never the company's blurb, its benefits or its legal text.
//
// Each skill has a name (what we store) and other spellings:
//   - aliases match in any letter case ("Golang", "MS Excel");
//   - exact spellings match only as written ("CPA", "Excel": "excel" is a verb);
//   - ambiguous spellings are everyday words too ("Go", "R", "Swift", "Word"),
//     so they count only as written, beside another skill on the same line
//     ("Python, Go or Rust"), and never glued to the next word ("Go-getter");
//   - a licence, a certificate or a practice ("Payroll", "Project management")
//     counts only in the requirements or nice-to-haves: in the duties they are
//     often other people ("report to the RN") or another team;
//   - a spoken language with an ISO 639-1 code is no skill: it is read as a
//     required or nice-to-have language instead (spoken.go); one without a
//     code (Cantonese, ASL) counts only on a line that talks about speaking
//     it ("fluent Cantonese");
//   - a spelling that is something else beside certain words ("not_with")
//     never counts on a line with them: Singapore's "AWS" beside "salary" or
//     "variable bonus" is the Annual Wage Supplement.
//
// The employer's own name is never a skill ("value for our customers and Braze").

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// MaxSkills is the most skills kept for one job: the rest are seldom what it is about.
const MaxSkills = 25

//go:embed data/skills.json
var skillsJSON []byte

// skillEntry is one skill in data/skills.json.
type skillEntry struct {
	Name      string    `json:"name"`
	Aliases   []string  `json:"aliases"`
	Exact     []string  `json:"exact"`
	Ambiguous []string  `json:"ambiguous"`
	Kind      skillKind `json:"kind"`
	NotWith   []string  `json:"not_with"`
	// Code is a spoken language's ISO 639-1 code ("" for any other skill).
	Code string `json:"code"`
}

// skillKind is what sort of skill an entry is; "" is a tool, read anywhere in the job's parts.
type skillKind string

const (
	languageSkill   skillKind = "language"
	credentialSkill skillKind = "credential"
	practiceSkill   skillKind = "practice"
)

// skillSpelling is what one spelling found in a text stands for.
type skillSpelling struct {
	name      string
	kind      skillKind
	ambiguous bool
	code      string // a spoken language's ISO 639-1 code
}

// foundSkill is one spelling found in a line, and where it is (byte offsets).
type foundSkill struct {
	skillSpelling
	start, end int
}

type skillDictionary struct {
	byLower map[string]skillSpelling  // names and aliases, by their lower case
	byExact map[string]skillSpelling  // exact and ambiguous spellings, as written
	longest int                       // the longest spelling, in bytes
	notWith map[string]*regexp.Regexp // by name: words on a line that make the spelling something else
	// spokenWords are the first words of every spelling of a language with a
	// code, in lower case: a quick test before the slower find (spoken.go
	// reads every line).
	spokenWords map[string]bool
}

var skillWords = sync.OnceValue(func() *skillDictionary {
	var entries []skillEntry
	if err := json.Unmarshal(skillsJSON, &entries); err != nil {
		panic("rules: skills.json: " + err.Error())
	}
	d := &skillDictionary{byLower: map[string]skillSpelling{}, byExact: map[string]skillSpelling{}, notWith: map[string]*regexp.Regexp{}}
	d.spokenWords = map[string]bool{}
	add := func(to map[string]skillSpelling, spelling string, s skillSpelling) {
		to[spellingKey(spelling)] = s
		d.longest = max(d.longest, len(spelling))
		if words := letterWords(spelling); s.code != "" && len(words) > 0 {
			d.spokenWords[words[0]] = true
		}
	}
	for _, e := range entries {
		if len(e.NotWith) > 0 {
			words := make([]string, len(e.NotWith))
			for i, w := range e.NotWith {
				words[i] = regexp.QuoteMeta(w)
			}
			d.notWith[e.Name] = regexp.MustCompile(`(?i)\b(` + strings.Join(words, "|") + `)\b`)
		}
		written := map[string]bool{}
		for _, s := range append(append([]string{}, e.Exact...), e.Ambiguous...) {
			written[s] = true
		}
		spellings := e.Aliases
		if !written[e.Name] {
			spellings = append([]string{e.Name}, spellings...)
		}
		for _, s := range spellings {
			add(d.byLower, strings.ToLower(s), skillSpelling{name: e.Name, kind: e.Kind, code: e.Code})
		}
		for _, s := range e.Exact {
			add(d.byExact, s, skillSpelling{name: e.Name, kind: e.Kind, code: e.Code})
		}
		for _, s := range e.Ambiguous {
			add(d.byExact, s, skillSpelling{name: e.Name, kind: e.Kind, ambiguous: true, code: e.Code})
		}
	}
	return d
})

// spellingKey is a spelling with every run of spaces or hyphens one space
// ("Spring-Boot" = "Spring Boot", "T-SQL" = "T SQL").
func spellingKey(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	gap := false
	for _, r := range s {
		if r == '-' || unicode.IsSpace(r) {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte(' ')
		}
		gap = false
		b.WriteRune(r)
	}
	return b.String()
}

// A line that talks about speaking a language, in the languages we see most.
var languageCue = re(`\b(flu[eêé]n\w*|proficien\w*|bil[ií]ng\w*|native|speak\w*|spoken|written|verbal|language|mother tongue|[abc][12]\b|business[- ]level|kenntnisse|sprachkenntnisse|verhandlungssicher|flie[ßs]end|sprache|courant|ma[iî]trise|fluid[oa]|fluente|nivel|niveau|idioma|l[íi]ngua|langue|taal|vloeiend|dominio|domínio|conoscenza|padronanza|madrelingua|livello|beheersing|moedertaal|spreek\w*|sprechen|parl[eéa]\w*|habla\w*|falar|j[ęe]zyk\w*|znajomo\w*|biegł\w*|płynn\w*|poziom\w*|communication skills)|kenntnisse`, "i")

var gradeBefore = re(`\b(class|level|type|grade|tier|plan|vitamin|section|part|category|schedule|model|option|phase|zone|block|unit|step|item|series)\s*$`, "i")

// skillsIn is the skills a posting's job parts (jobLines) ask for, by name, in
// the order they first appear, at most MaxSkills.
func skillsIn(lines []partLine, employer string) []string {
	d := skillWords()
	own, ownWord := strings.ToLower(strings.TrimSpace(employer)), firstWord(employer)
	var out []string
	for _, l := range lines {
		for _, f := range d.find(l.text) {
			switch {
			case f.kind != "" && l.kind == DutiesSection,
				f.code != "",
				f.kind == languageSkill && !languageCue.MatchString(l.text),
				own != "" && (strings.ToLower(f.name) == own || strings.ToLower(f.name) == ownWord),
				d.notWith[f.name] != nil && d.notWith[f.name].MatchString(l.text):
				continue
			}
			out = appendNew(out, f.name)
			if len(out) == MaxSkills {
				return out
			}
		}
	}
	return out
}

// find is the skills one line names, in order. An ambiguous spelling needs a
// clear tool beside it on the same line ("Python, Go"), not a practice or a
// language ("Spring 2026 leader in Payroll").
func (d *skillDictionary) find(line string) []foundSkill {
	var found []foundSkill
	for i := 0; i < len(line); {
		if s, end := d.longestAt(line, i); end > 0 {
			found = append(found, foundSkill{s, i, end})
			i = end
			continue
		}
		_, w := utf8.DecodeRuneInString(line[i:])
		i += w
	}
	out := found[:0]
	for _, f := range found {
		if !f.ambiguous || otherSkill(found, f.name) {
			out = append(out, f)
		}
	}
	return out
}

// longestAt is the longest skill spelled from line[start:] that stands alone,
// and where it ends (-1 when none does). A name in any case comes before an
// exact spelling of the same length.
func (d *skillDictionary) longestAt(line string, start int) (skillSpelling, int) {
	if start > 0 {
		if prev, _ := utf8.DecodeLastRuneInString(line[:start]); skillRune(prev) {
			return skillSpelling{}, -1
		}
	}
	// A spelling starts at its first letter, never at a gap ("- German": the name is "German").
	if r, _ := utf8.DecodeRuneInString(line[start:]); unicode.IsSpace(r) || r == '-' {
		return skillSpelling{}, -1
	}
	// Where a spelling could end: before any character that can't continue a name.
	var ends []int
	for j := start; j < len(line) && j-start <= d.longest; {
		_, w := utf8.DecodeRuneInString(line[j:])
		j += w
		if j == len(line) {
			ends = append(ends, j)
			break
		}
		if next, _ := utf8.DecodeRuneInString(line[j:]); !skillRune(next) {
			ends = append(ends, j)
		}
	}
	for k := len(ends) - 1; k >= 0; k-- {
		end := ends[k]
		text := line[start:end]
		if s, ok := d.byLower[spellingKey(strings.ToLower(text))]; ok && standsAlone(line, start, end, false) {
			return s, end
		}
		s, ok := d.byExact[spellingKey(text)]
		if !ok || !standsAlone(line, start, end, s.ambiguous) {
			continue
		}
		// "Class C", "Level R": a letter that names a grade, not a language.
		if s.ambiguous && end-start == 1 && gradeBefore.MatchString(line[:start]) {
			continue
		}
		return s, end
	}
	return skillSpelling{}, -1
}

// namesSpoken says whether a line may name a spoken language with a code.
func (d *skillDictionary) namesSpoken(line string) bool {
	for _, w := range letterWords(line) {
		if d.spokenWords[w] {
			return true
		}
	}
	return false
}

// otherSkill says whether the line names a clear tool besides name.
func otherSkill(found []foundSkill, name string) bool {
	for _, f := range found {
		if f.name != name && !f.ambiguous && f.kind == "" {
			return true
		}
	}
	return false
}

// standsAlone says whether line[start:end] is a whole word: not inside a longer
// one ("Go" in "Google", "C" in "C++"), not a piece of a dotted or joined name
// ("Vue" in "Vue.js", "R" in "R&D"). A hyphen after is fine ("SAP-Kenntnisse"),
// except for an ambiguous spelling ("Go-getter").
func standsAlone(line string, start, end int, ambiguous bool) bool {
	if start > 0 {
		prev, w := utf8.DecodeLastRuneInString(line[:start])
		if skillRune(prev) {
			return false
		}
		before, _ := utf8.DecodeLastRuneInString(line[:start-w])
		if start-w > 0 && (prev == '.' || prev == '&' || (ambiguous && prev == '-')) && (unicode.IsLetter(before) || unicode.IsDigit(before)) {
			return false
		}
	}
	if end < len(line) {
		next, w := utf8.DecodeRuneInString(line[end:])
		if skillRune(next) {
			return false
		}
		after, _ := utf8.DecodeRuneInString(line[end+w:])
		if end+w < len(line) && (next == '.' || next == '&' || (ambiguous && next == '-')) && (unicode.IsLetter(after) || unicode.IsDigit(after)) {
			return false
		}
	}
	return true
}

// skillRune is a character that continues a skill's name ("C++", "C#", "S3").
func skillRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '+' || r == '#'
}

// SkillName is the stored name of a skill as someone types it ("golang",
// "go", "react.js", "PYTHON" → "Go", "Go", "React", "Python"), or the text as given when
// the dictionary doesn't know it, so a filter meets the names the rules store.
func SkillName(typed string) string {
	d := skillWords()
	key := spellingKey(strings.TrimSpace(typed))
	if s, ok := d.byExact[key]; ok {
		return s.name
	}
	lower := strings.ToLower(key)
	if s, ok := d.byLower[lower]; ok {
		return s.name
	}
	// A person types "go" or "excel" in lower case: an exact spelling, any case.
	for spelling, s := range d.byExact {
		if strings.ToLower(spelling) == lower {
			return s.name
		}
	}
	return strings.TrimSpace(typed)
}
