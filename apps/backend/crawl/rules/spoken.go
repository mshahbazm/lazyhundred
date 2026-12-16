package rules

// ── spoken languages: the ones a job requires and the ones nice to have ─────
//
// Read from the skill dictionary's languages (data/skills.json, each with its
// ISO 639-1 code) in the job's own parts, by what each statement says:
//   - required: "must speak German", "fluent Dutch", "German C1",
//     "Deutschkenntnisse erforderlich", "verhandlungssicheres Deutsch", or a
//     language listed under the requirements;
//   - nice to have: "German is a plus", "bonus if you speak French", "von
//     Vorteil", "un atout", or a language listed under the nice-to-haves;
//   - not needed: "no German required", "keine Deutschkenntnisse
//     erforderlich" (never required, whatever another line says);
//   - "our working language is English", "English is enough": English is
//     required, read in the company's and benefits' parts too.
//
// The language the posting is written in is required too (a reader who can't
// read it can't do the job's paperwork either), unless the text says
// otherwise: "German is a plus" makes it nice to have, "no German needed"
// not needed, and "the working language is English" or "English is enough"
// in a German posting waives German.
//
// A language counts only when its sentence is about speaking ("fluent",
// "language", "Kenntnisse", "C1"…; "written" or "native" only right beside
// it) or a verdict or level sits right beside it ("German required",
// "excellent German"). A language name used as an adjective is no language:
// "German market", "mercado español", "our German team", "Korean users". A
// statement in brackets covers only its own languages: "German (French is a
// plus)". Languages offered as alternatives ("German or French", "one of",
// "such as") are never required: the person needs only one. When a statement
// is unclear it says nothing.

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// A statement that the language is required: an explicit must, which beats a
// nice-to-have heading, or a level that is a requirement where nothing says
// otherwise ("fluent", "C1", "verhandlungssicher").
const requiredWords = mustWords + `|` + fluencyWords

const mustWords = `required|requirement|requires?|must|mandatory|essential|essentiel\w*|esencial|essencial|essenziale|necessary|needed|need to|` +
	`erforderlich|vorausgesetzt|voraussetzung|zwingend|muss|` +
	`exig\w*|obligatoire|requis\w*|indispensable|` +
	`imprescindible|obligatori[oa]|requerid[oa]|necesari[oa]|` +
	`obrigatóri[oa]|exigid[oa]|necessári[oa]|` +
	`richiest[oa]|obbligatori[oa]|indispensabile|` +
	`vereist|verplicht|noodzakelijk|` +
	`wymagan\w*|wymóg|konieczn\w*|niezbędn\w*`

const fluencyWords = `flu[eêé]n\w*|native|mother[- ]tongue|proficien\w*|business[- ](level|fluent|fluency|proficiency)|full professional|[abc][12]\b|` +
	`enough|sufficient|suffices?|is fine|are fine|` +
	`verhandlungssicher\w*|flie[ßs]end\w*|muttersprach\w*|reicht|genügt|ausreichend\pL*|` +
	`courant\w*|suffit|suffisant|` +
	`fluid[oa]|nativ[oa]|suficiente|basta|fluente|sufficiente|madrelingua|` +
	`vloeiend\w*|moedertaal|volstaat|voldoende|` +
	`biegł\w*|płynn\w*|wystarcz\w*`

// A level said after the language too ("inglés avanzado", "English: advanced").
const levelWords = `excellent\w*|bilingual|bilingue|bilíngue|advanced|intermediate|upper[- ]intermediate|basic|sehr gut\w*|ausgezeichnet\w*|perfekt\w*|avanzad[oa]|intermedi[oa]|básic[oa]|avançad[oa]|avanzat[oa]|ottim[oa]|eccellente|uitstekend\w*|zaawansowan\w*|komunikatywn\w*`

// A statement that the language is a plus (preferenceWords is the requirement rules' own list).
const niceWords = preferenceWords + `|preferable|favou?rable|helps|hilfreich|helfen|ideal\W*$|advantage\w*|(an?|un|une|ein|eine|een|um|uma|uno)\s+(\pL+\s+)?plus|(big|huge|real|definite|strong) plus|plus\W*$|plusem|asset|beneficial|welcome|appreciated|optional|` +
	`vorteil\w*|wünschenswert|pluspunkt|gerne gesehen|idealerweise|willkommen|` +
	`atout|souhait\w*|appréci\w*|bienvenu\w*|idéalement|` +
	`valorable|valorar\w*|valora\w*|deseable|preferible|idealmente|` +
	`diferencial|vantagem|vantajos\w*|desejáve(l|is)|desejad[oa]s?|valorizad[oa]s?|preferencia(l|is)|` +
	`preferibil\w*|gradit[oaie]|titolo preferenziale|apprezzat[oaie]|vantaggio|` +
	`pré\s|pré$|pluspunt|gewenst|wenselijk|mooi meegenomen|bij voorkeur|aanbeveling|` +
	`mile widzian\w*|atut\w*|preferowan\w*`

var (
	requiredCue = re(`\b(`+requiredWords+`)`, "i")
	// "In addition to English, …", "en plus de l'anglais": that language is taken for granted.
	givenBefore = re(`\b(in addition to|besides|beyond|apart from|aside from|on top of|en plus de|além d[aoe]s?|además de(l)?|oltre (a|al|all)|naast|oprócz|neben|zusätzlich zu)\s+(the\s+|l'|le\s+|la\s+|el\s+|o\s+|il\s+|dem\s+|de\s+)?$`, "i")
	// "Languages other than English": nothing said about English.
	otherThan = re(`\b(other than|autres? que|distint[oa]s? del?|diferentes? d[eo]|außer)\s+(the\s+|l'|le\s+|el\s+|o\s+|dem\s+)?$`, "i")
	// Words after an English language name that leave it the language ("English skills",
	// "German and", "French is", "German C1"); any other word makes it an adjective.
	aboutTheLanguage = re(`^(and|or|nor|as|at|to|for|with|in|on|by|of|from|is|are|was|be|being|both|plus|also|only|`+
		`not|isn|never|no|good|preferable|favourable|favorable|bilingual|communicator|verbally|oral|orally|`+
		`conversation|conversational|comprehension|helps|preference|ideal|big|`+
		`would|will|must|should|may|can|a|an|the|`+
		`required|requirement|preferred|mandatory|essential|desired|desirable|necessary|needed|optional|nice|advantage|`+
		`advantageous|bonus|asset|beneficial|ideally|preferably|strongly|highly|very|well|`+
		`considered|welcome|welcomed|appreciated|helpful|useful|valued|recommended|counts|wanted|expected|important|`+
		`skills?|proficiency|proficient|language|languages|speakers?|spoken|written|writing|reading|fluency|fluent|`+
		`fluently|level|native|natively|communication|knowledge|abilities|ability|certificate|certification|test|`+
		`equivalent|mother|tongue|[abc][12]|ielts|toefl|cefr|etc|eg|ie)$`, "i")
	// A bracket about languages it doesn't name ("la maîtrise d'une autre langue est un
	// plus", "additional EU languages are a plus") says nothing of the one before it.
	otherLanguages = re(`\b(languages?|langues?|idiomas?|l[íi]nguas?|lingu[ae]|sprach\pL*|talen|taal|język\pL*)\b`, "i")
	// A level right after the name: "French business-level English", "German native-level".
	levelAfter = re(`^\s+\pL+-level\b`, "i")
	// Cue words too loose alone ("written reports", "React Native"); they count right beside a language.
	weakCue = re(`^(written|verbal|spoken|native|communication skills)$`, "i")
	// Between a language and a statement about it: "Deutsch ist nicht erforderlich", "Finnisch (kein Muss!)",
	// "German skills (not required)".
	linkBefore = re(`^[\s:()\-–]*((language\s+)?(skills?|knowledge|proficiency|level|kenntnisse|connaissances?|conocimientos?|conhecimentos?)[\s:()\-–]*)?((is|are|ist|sind|est|es|é|è|jest|n['’]est|isn['’]t)\s*)?$`, "i")
	// The dictionary's spellings with the skill noun in them: "Englischkenntnisse".
	knowledgeSpelling = re(`kenntniss`, "i")
	// A line's label: up to three words, then a colon or a full stop ("Language skills. You …").
	lineLabel = re(`^\W*(\pL+(?:[ -]\pL+){0,2})\s*[:.]\s`, "")
	mustCue   = re(`\b(`+mustWords+`)`, "i")
	// "English is enough", "Englisch reicht aus", "l'anglais suffit", right after the language.
	enoughAfter = re(`^(\s+\S+){0,2}?\s+((is|are|es|é|è|ist|est|jest)\s+(enough|sufficient|suficiente|sufficiente|suffisant|voldoende|fine|genug|ausreichend|wystarczając\w*)|reicht|genügt|suffit|suffices|basta|volstaat|wystarcz\w*)\b`, "i")
	niceCue     = re(`\b(`+niceWords+`)`, "i")
	// A level or a kind word: the line says how well, without saying must or plus.
	levelCue = re(`\b(`+levelWords+`|very good|good|strong|perfect|solid|great|working knowledge|knowledge|skills|level|command|`+
		`gut\w*|kenntnisse|bon(ne)?|connaissances?|buen[oa]?|conocimientos?|bom|boa|conhecimentos?|buon[oa]?|conoscenza|goed\w*|kennis|dobr\w*|bardzo|znajomo\w*)`, "i")
	// "Our working language is English": English is required, wherever the posting says it.
	workingLanguage = re(`\b((working|company|office|business|corporate|official|team|internal|day-to-day) language|`+
		`arbeitssprache|unternehmenssprache|firmensprache|konzernsprache|teamsprache|`+
		`langue (de travail|officielle|de l'entreprise)|idioma (de trabajo|oficial|corporativo)|língua (de trabalho|oficial)|lingua (di lavoro|ufficiale|aziendale)|`+
		`werktaal|voertaal|bedrijfstaal|język (roboczy|firmowy)|-speaking (team|environment|company|workplace|office|culture))`, "i")
	// "No German required", "keine Deutschkenntnisse erforderlich", "sans parler français".
	notNeededCue = re(`((\b(no|not|zero|none)\b|n['’]t\b)(\s+\S+){0,4}?\s*\b(required|requirement|needed|necessary|mandatory|obligatory|a must|prerequisite|expected|essential)|`+
		`\b(don'?t|do not|doesn'?t|does not|won'?t|will not|needn'?t|no need to)\s+(need|require|have to|speak|expect)|`+
		`\b(keine?|nicht)\b(\s+\S+){0,4}?\s*(erforderlich|notwendig|nötig|vorausgesetzt|voraussetzung|zwingend|benötigt|muss|pflicht)|`+
		`\b(brauchst|brauchen|benötigst|musst|müssen)\s+(du\s+|sie\s+)?(keine?|nicht)\b|\bkein muss|`+
		`\b(pas|aucune?)\b(\s+\S+){0,4}?\s*(requis|nécessaire|obligatoire|exigé|indispensable|besoin)|`+
		`\bno\b(\s+\S+){0,4}?\s*(necesari[oa]|imprescindible|obligatori[oa]|requerid[oa]|requiere|requisito|indispensable|necesitas|hace falta)|`+
		`\bn[ãa]o(\s+\S+){0,4}?\s*(necessári[oa]|obrigatóri[oa]|exigid[oa]|requisito|imprescindível|precisa)|`+
		`\bnon\b(\s+\S+){0,4}?\s*(richiest[oa]|necessari[oa]|obbligatori[oa]|indispensabile|requisito)|`+
		`\b(niet|geen)\b(\s+\S+){0,4}?\s*(vereist|nodig|noodzakelijk|verplicht|vereiste|must)|\bhoef\w*\s+(je\s+)?geen|`+
		`\bnie\b(\s+\S+){0,4}?\s*(wymagan\w*|konieczn\w*|niezbędn\w*|musisz)|`+
		// "without speaking German", "ohne Deutschkenntnisse", "sans parler français"; never "without an accent".
		`\b(without|ohne|sans|sin|sem|senza|zonder|bez)\s+(\S+\s+){0,2}?(speak\w*|knowledge|fluen\w*|prior|\w*kenntniss\w*|sprech\w*|parler|connaissances?|hablar|conocimientos?|falar|conhecimentos?|parlare|conoscenz\w*|spreken|kennis|znajomo\w*|mówi\w*))`, "i")
	// Languages offered as alternatives: any one of them does.
	alternativesCue = re(`\b(one of|any of|at least one|one or more|either|such as|eg|for example|including|particularly|in particular|especially|eine der|einer der|zB|un des|une des|par exemple|tels? que|uno de|por ejemplo|um dos|ad esempio|una delle|een van|zoals|bijvoorbeeld|jeden z|jednego z|`+
		`(another|additional|other|second|further|weiteren?|autres?|otr[oa]s?|outr[oa]s?|altr[ieao]|anderen?|inn[ey]) (\w+ )?(languages?|sprachen?|langues?|idiomas?|línguas?|lingue|lingua|talen|taal|języki?))\b`, "i")
	// Between two languages of a list, only joins (and brackets): "French, Spanish or German",
	// "German (C1) and / or Dutch". A list with an "or" in it is alternatives; "English/Spanish" is both.
	listBetween = re(`^(\s|,|/|&|-|\(|\)|['’]|\b(de|del|du|des|d|l|la|le|el|em|en|in|auf|op|w|the|der|die|das|dem|or|oder|ou|o|of|lub|albo|and|und|et|y|e|en|i|oraz)\b)*$`, "i")
	// Words after "X speaking" that leave it about the person: joins, verbs, prepositions.
	notDescribed  = regexp.MustCompile(`(?i)^(and|or|und|oder|et|ou|y|o|e|en|i|is|are|was|be|a|an|the|with|to|for|at|in|on|of|as|ist|sind|est|es|é|è|jest|required|preferred|essential|mandatory|necessary|fluently)$`)
	groupsBetween = re(`,\s*(or|oder|ou|o|of|lub|albo)\b`, "i")
	andBetween    = re(`&|\b(and|und|et|y|e|en|i|oraz)\b`, "i")
	orBetween     = re(`\b(or|oder|ou|o|of|lub|albo)\b`, "i")
	// A list that ends in a language we don't know: "Telugu, Tamil, or Kannada".
	orAfter  = re(`^[\s,]*(or|oder|ou|o|of|lub|albo)\s+\pL`, "i")
	brackets = re(`\([^()]*\)`, "")

	// What is left of a line that only lists languages ("- Dutch", "English, German").
	onlyList = re(`(?i)^[\s\-•*·,/&()]*((and|or|und|oder|et|ou|y|o|e|en|of|i|oraz|lub)[\s\-•*·,/&()]+)*$`, "")

	// Clauses end at sentence marks; their parts at commas, brackets, dashes and joining words.
	clauseEnd   = re(`[.;!?]+(\s|$)`, "")
	partBreak   = re(`\s*[,:/–—]\s*|\s+-\s+|\s+(and|but|while|whereas|as well as|with|und|aber|sowie|sondern|mit|et|mais|avec|y|pero|con|e|mas|com|ma|en|maar|met|i|oraz|ale)\s+`, "i")
	abbreviated = strings.NewReplacer("e.g.", "eg", "E.g.", "eg", "i.e.", "ie", "z.B.", "zB", "z. B.", "zB", "bzw.", "bzw", "etc.", "etc", "np.", "np", "p.ex.", "pex", "p. ex.", "pex",
		// "Spanish and/or Portuguese" is a choice.
		"and/or", "or", "und/oder", "oder", "et/ou", "ou", "y/o", "o", "e/ou", "ou", "en/of", "of", "i/lub", "lub",
		// One phrase, not two parts: "gute Englischkenntnisse in Wort und Schrift helfen Dir weiter".
		"in Wort und Schrift", "in Wort-und-Schrift", "in woord en geschrift", "in woord-en-geschrift")

	// Right beside the language, a verdict or a level: "German required", "German (C1)",
	// "German is a plus", "excellent German", "German skills".
	verdictAfter = re(`(?i)^[\s:()\-–]*((no|não|nie|non)\s+)?((is|are|isn['’]t|aren['’]t|would be|will be|ist|wäre|est|n['’]est|es|sera|será|sarà|jest|będzie|é|è)\s+)?((not|nicht|kein\pL*|pas|no|não|niet|non|nie)\s+)?((an?|een|un|une|ein|eine|um|uma|von)\s+(\pL+\s+)?)?(written|spoken|verbal|oral|`+requiredWords+`|`+niceWords+`|`+levelWords+`|((communication|conversation(al)?)\s+)?skills|proficiency|(business\s+)?level|speaker|speaking|kenntnisse|niveau|nivel|livello|poziom)`, "")
	levelBefore  = re(`(?i)(\b(fluent|excellent|good|strong|advanced|native|perfect|solid|business|professional|clear|`+
		`((near[- ])?native|business|professional|conversational|working|fluent)[- ]level|working knowledge of|sehr gute[ns]?|gute[ns]?|flie[ßs]ende[ns]?|verhandlungssichere[ns]?|perfekte[ns]?|exzellente[ns]?|bon(ne)?|buen|bom|boa|buona|ottim[oa]|goede?|uitstekende?|dobr\pL*|biegł\pL*|płynn\pL*|`+
		`(kenntnisse|command|proficiency|connaissances?|conocimientos?|conhecimentos?|conoscenz\pL*|padronanza|kennis|ma[iî]tris\pL*|dominio|domínio|znajomo\pL*)`+
		`(\s+(in|of|en|de|do|da|del|della|di|van|des|der|im))?(\s+(the|le|la|el|o|a|il|l|dell|d|język\pL*))?`+
		// "communicator in both German and English", "communicate fluently in French"
		`|communicat\pL*(\s+(skills|fluently|effectively))?\s+in(\s+both)?)`+
		// "excellent written and spoken English", "fluent in written and spoken German"; and the
		// pair alone: "written and spoken English"
		`(\s+in)?(\s+(written|spoken|verbal|oral|business)(\s+(and|&|or)\s+(written|spoken|verbal|oral))?)?`+
		`|\b(written|spoken|verbal|oral)\s+(and|&)\s+(written|spoken|verbal|oral))\W*$`, "")

	// A language name beside these words is a country's adjective: "German market", "mercado español".
	marketWord = regexp.MustCompile(`(?i)^(markets?|customers?|clients?|company|companies|citizens?|citizenship|nationality|nationals?|passport|law|laws|legal|tax|gaap|entity|entities|subsidiary|region|territory|branch|operations|retail|banking|healthcare|residency|residents?|government|authorities|regulations?|regulatory|accounting|payroll|standards|employment|labou?r|based|countries|country|regions?|world|audiences?|communit(y|ies)|population|driving|licen[cs]es?|oems?|executives|mercados?|clientes?|empresas?|mercato|clienti|azienda|marché|société|entreprise|markt|kunden|unternehmen|nationalité|nacionalidad|nacionalidade|cittadinanza|staatsbürgerschaft|klanten|bedrijf|rynek|rynku|klientów|firmy?)$`)
)

// verdict is what one statement says about a language.
type verdict int

const (
	noVerdict verdict = iota
	requiredVerdict
	niceVerdict
	notNeededVerdict
)

// spokenTally gathers the verdicts across a posting, languages in the order first named.
type spokenTally struct {
	order     []string
	required  map[string]bool
	nice      map[string]bool
	notNeeded map[string]bool
	// Required as the working language or as enough on its own ("English is enough").
	enough map[string]bool
}

func (t *spokenTally) add(code string, v verdict) {
	if v == noVerdict {
		return
	}
	t.order = appendNew(t.order, code)
	switch v {
	case requiredVerdict:
		t.required[code] = true
	case niceVerdict:
		t.nice[code] = true
	case notNeededVerdict:
		t.notNeeded[code] = true
	}
}

// spokenLanguagesIn is the spoken languages a posting requires and the ones
// nice to have, as ISO 639-1 codes in the order it names them, the posting's
// own language (written, its ISO code or "") first when it is required by
// being written in. lines are its job parts (jobLines); the company's and
// benefits' parts are read only for the working language and for languages
// not needed.
func spokenLanguagesIn(lines []partLine, sections []Section, written string) (required, nice []string) {
	t := &spokenTally{required: map[string]bool{}, nice: map[string]bool{}, notNeeded: map[string]bool{}, enough: map[string]bool{}}
	for _, l := range lines {
		readSpoken(l.text, l.kind, t)
	}
	for _, s := range sections {
		switch s.Kind {
		case CompanySection, BenefitsSection, ProcessSection:
			for _, l := range s.Lines {
				if workingLanguage.MatchString(l) || notNeededCue.MatchString(l) {
					readSpoken(l, s.Kind, t)
				}
			}
		}
	}
	if written != "" && t.writtenRequired(written) {
		required = append(required, written)
	}
	for _, code := range t.order {
		switch {
		case t.required[code] && !t.notNeeded[code]:
			required = appendNew(required, code)
		case t.nice[code]:
			nice = append(nice, code)
		}
	}
	return required, nice
}

// writtenRequired says whether the language a posting is written in is
// required by that alone: not when the text says what it is (a plus, not
// needed), nor when it names another working language or another language
// as enough.
func (t *spokenTally) writtenRequired(written string) bool {
	if t.notNeeded[written] || t.nice[written] {
		return false
	}
	return len(t.enough) == 0 || t.enough[written]
}

// spokenMention is one language named in a clause, where, and the part of the clause it is in.
type spokenMention struct {
	code       string
	start, end int
	part       int
	// stated: a level or verdict sits right beside it (or its list), not only somewhere in the sentence.
	stated bool
}

// readSpoken reads one line of a posting, under a section of kind, into t.
func readSpoken(line string, kind SectionKind, t *spokenTally) {
	if !skillWords().namesSpoken(line) {
		return
	}
	line = abbreviated.Replace(line)
	// A line labelled as about languages ("Languages: …", "Sprache. Deutsch …") is about speaking throughout.
	about := false
	if label := lineLabel.FindStringSubmatch(line); label != nil {
		about = languageCue.MatchString(label[1]) && len(spokenNames(label[1])) == 0
	}
	start := 0
	for _, end := range clauseEnd.FindAllStringIndex(line, -1) {
		// A question asks, it doesn't require: "Do you have Spanish spoken trainers/training
		// materials?" in a requirements list of questions and answers.
		if !strings.Contains(line[end[0]:end[1]], "?") {
			readClause(line[start:end[0]], kind, about, t)
		}
		start = end[1]
	}
	readClause(line[start:], kind, about, t)
}

// readClause reads one sentence. about: it is known to be about speaking (its line's
// label says so, or it lists nothing but languages).
func readClause(clause string, kind SectionKind, about bool, t *spokenTally) {
	found := spokenNames(clause)
	// The clause's parts, and which part each language is in. A bracket stays with its
	// part when it is a short verdict ("Portuguese (nice to have)", "German skills (not
	// required)") or names languages without one ("Good English (and German) skills",
	// "Bilingual (English/French)"). One naming a language with its own verdict, or saying
	// more, is a part of its own: "Deutschkenntnisse (Englischkenntnisse von Vorteil)",
	// "English (additional EU languages are a plus)".
	var attached [][]int
	var breaks [][]int
	var ownBracket, plainBracket []int // where each bracket part starts: naming languages, or none
	for _, b := range brackets.FindAllStringIndex(clause, -1) {
		inside := clause[b[0]+1 : b[1]-1]
		names := len(spokenNames(inside)) > 0
		verdictInside := niceCue.MatchString(inside) || requiredCue.MatchString(inside) || notNeededCue.MatchString(inside)
		if (!names && len(strings.Fields(inside)) <= 4) || (names && !verdictInside) {
			attached = append(attached, b)
			continue
		}
		breaks = append(breaks, []int{b[0], b[0] + 1}, []int{b[1] - 1, b[1]})
		if names || otherLanguages.MatchString(inside) {
			ownBracket = append(ownBracket, b[0]+1)
		} else {
			plainBracket = append(plainBracket, b[0]+1)
		}
	}
	for _, b := range partBreak.FindAllStringIndex(clause, -1) {
		if !within(b[0], attached) {
			breaks = append(breaks, b)
		}
	}
	slices.SortFunc(breaks, func(x, y []int) int { return x[0] - y[0] })
	parts := [][2]int{}
	afterColon := []bool{false} // afterColon[i]: part i follows a colon ("English: preferred")
	from := 0
	for _, b := range breaks {
		if b[0] < from {
			continue
		}
		parts = append(parts, [2]int{from, b[0]})
		afterColon = append(afterColon, strings.Contains(clause[b[0]:b[1]], ":"))
		from = b[1]
	}
	parts = append(parts, [2]int{from, len(clause)})
	partOf := func(at int) int {
		for i, p := range parts {
			if at < p[1] || i == len(parts)-1 {
				return i
			}
		}
		return len(parts) - 1
	}
	// A bracket naming languages covers only them: "German (French is a plus)". One naming
	// none covers the part right before it: "Spanish (would be a real plus)".
	ownBracketPart := make([]bool, len(parts))
	plainBracketPart := make([]bool, len(parts))
	for i, p := range parts {
		ownBracketPart[i] = slices.Contains(ownBracket, p[0])
		plainBracketPart[i] = slices.Contains(plainBracket, p[0])
	}

	// About speaking: this sentence says so by a strong cue ("fluent", "Kenntnisse", "C1";
	// never "written" or "native" alone, which as often describe something else: "React
	// Native", "written reports"), not another sentence on the line. A language name used
	// as an adjective ("our German team", "Korean users") is no language at all (spokenNames).
	aboutSpeaking := about || speakingIn(clause) || workingLanguage.MatchString(clause)
	// Without a cue in the sentence, a language counts when a verdict or a level sits right
	// beside it, and so does the list it is in: "German, English and French required".
	// stated: a level or verdict right beside it, or beside the list it is in: the
	// sentence asks for the language itself ("excellent English and German", "Englischkenntnisse").
	stated := make([]bool, len(found))
	for i, f := range found {
		// A spelling that carries the noun ("Englischkenntnisse") states it too.
		stated[i] = verdictAfter.MatchString(clause[f.end:]) || levelBefore.MatchString(clause[:f.start]) ||
			knowledgeSpelling.MatchString(clause[f.start:f.end])
	}
	stated = spreadAlongLists(clause, found, stated)
	read := make([]bool, len(found))
	for i := range found {
		read[i] = aboutSpeaking || stated[i]
	}
	read = spreadAlongLists(clause, found, read)
	var mentions []spokenMention
	for i, f := range found {
		if read[i] && f.code != "" && !otherThan.MatchString(clause[:f.start]) {
			mentions = append(mentions, spokenMention{code: f.code, start: f.start, end: f.end, stated: stated[i]})
		}
	}
	if len(mentions) == 0 {
		if !aboutSpeaking && len(found) > 0 && onlyLanguages(clause) {
			readClause(clause, kind, true, t)
		}
		return
	}

	languagesIn := make([]int, len(parts))
	for i := range mentions {
		mentions[i].part = partOf(mentions[i].start)
		languagesIn[mentions[i].part]++
	}

	// Not needed: the parts a "no … required" phrase about a language covers. It is about
	// one when it names a language or speaking ("no German required", "ohne
	// Deutschkenntnisse") or follows the language ("Deutsch ist nicht erforderlich",
	// "Finnisch (kein Muss!)"); "German C1 (no sponsorship required)" says nothing of German.
	notNeeded := make([]bool, len(parts))
	for _, m := range notNeededCue.FindAllStringIndex(clause, -1) {
		span := clause[m[0]:m[1]]
		aboutLanguage := len(spokenNames(span)) > 0 || speakingIn(span)
		for _, f := range found {
			aboutLanguage = aboutLanguage || (f.end <= m[0] && linkBefore.MatchString(clause[f.end:m[0]]))
		}
		if !aboutLanguage {
			continue
		}
		for i := partOf(m[0]); i <= partOf(max(m[1]-1, m[0])); i++ {
			notNeeded[i] = true
		}
	}

	// Alternatives are never required: after "one of", "such as"…, and lists joined by "or".
	alternative := make([]bool, len(mentions))
	if loc := alternativesCue.FindStringIndex(clause); loc != nil {
		for i, m := range mentions {
			alternative[i] = m.start >= loc[0]
		}
	}
	// In a list, an "or" makes alternatives of the languages it joins and of those joined
	// to them by commas ("French, Spanish, Italian or German"); an "and" ends the choice:
	// "English and Spanish or Portuguese" asks for English.
	// ", or" offers whole groups ("Dutch and English, or French and English"): only what
	// every group names is asked for.
	joins := make([]string, len(mentions)) // joins[i]: between mentions i and i+1: "groups", "or", "and", "," or "" (no list)
	for i := 0; i+1 < len(mentions); i++ {
		between := brackets.ReplaceAllString(clause[mentions[i].end:mentions[i+1].start], "")
		switch {
		case !listBetween.MatchString(between):
		case groupsBetween.MatchString(between):
			joins[i] = "groups"
		case orBetween.MatchString(between):
			joins[i] = "or"
		case andBetween.MatchString(between):
			joins[i] = "and"
		default:
			joins[i] = ","
		}
	}
	if n := len(mentions); n > 0 && orAfter.MatchString(clause[mentions[n-1].end:]) {
		joins[n-1] = "or"
	}
	for i := range mentions {
		for k := i; k < len(joins) && (joins[k] == "," || joins[k] == "or"); k++ {
			if joins[k] == "or" {
				alternative[i] = true
				break
			}
		}
		for k := i - 1; k >= 0 && (joins[k] == "," || joins[k] == "or"); k-- {
			if joins[k] == "or" {
				alternative[i] = true
				break
			}
		}
	}
	for first := 0; first < len(mentions); {
		last, grouped := first, false
		for last+1 < len(mentions) && joins[last] != "" {
			grouped = grouped || joins[last] == "groups"
			last++
		}
		if grouped {
			var groups []map[string]bool
			group := map[string]bool{}
			for i := first; i <= last; i++ {
				group[mentions[i].code] = true
				if i == last || joins[i] == "groups" {
					groups = append(groups, group)
					group = map[string]bool{}
				}
			}
			for i := first; i <= last; i++ {
				inEvery := true
				for _, g := range groups {
					inEvery = inEvery && g[mentions[i].code]
				}
				alternative[i] = alternative[i] || !inEvery
			}
		}
		first = last + 1
	}
	// allAlternatives: every language of part p is one of a choice.
	allAlternatives := func(p int) bool {
		for i, m := range mentions {
			if m.part == p && !alternative[i] {
				return false
			}
		}
		return true
	}

	// What each part says by its own words, and whether that word comes after the part's
	// languages (it covers the list before it: "German, English and French required") or
	// before them (it covers what follows: "fluent German, English and French").
	own := make([]verdict, len(parts))
	after := make([]bool, len(parts))
	leveled := make([]bool, len(parts))
	mustIn := make([]bool, len(parts))
	for i, p := range parts {
		text := clause[p[0]:p[1]]
		// The last word of each kind: one after the languages covers the parts before, even
		// with a level ahead of them ("Fluência em Inglês (requisito obrigatório), alemão …").
		// A negated must is no must: "Spanish (nice to have, not mandatory)".
		unnegated := notNeededCue.ReplaceAllStringFunc(text, func(m string) string { return strings.Repeat(" ", len(m)) })
		niceAt, reqAt := lastMatch(niceCue, text), lastMatch(requiredCue, unnegated)
		if reqAt == nil {
			reqAt = lastMatch(workingLanguage, text)
		}
		at := -1
		switch {
		case niceAt != nil && reqAt != nil && languagesIn[i] > 1 && !allAlternatives(i):
			// "Fluent English and German a plus" in one breath: unclear. Of a choice, the level
			// is the plus's: "Fluent in Spanish or Portuguese a plus".
		case niceAt != nil:
			own[i], at = niceVerdict, niceAt[0]
		case reqAt != nil:
			own[i], at = requiredVerdict, reqAt[0]
		}
		if own[i] != noVerdict && !notNeeded[i] {
			last := -1
			for _, m := range mentions {
				if m.part == i {
					last = m.start - p[0]
				}
			}
			after[i] = at > last
			mustIn[i] = own[i] == requiredVerdict && mustCue.MatchString(text)
		}
		leveled[i] = levelCue.MatchString(text)
	}
	// covers says whether part j's verdict reaches part i: one naming no language reaches
	// every part, one after its languages the parts before, one before them the parts after;
	// a bracket naming languages only its own, one naming none the part right before it.
	covers := func(j, i int) bool {
		switch {
		case j == i || ownBracketPart[j]:
			return false
		case plainBracketPart[j]:
			return i == j-1
		}
		return languagesIn[j] == 0 || (j < i && !after[j]) || (j > i && after[j])
	}
	// strongFor: an explicit must that beats a nice-to-have heading reaches part p, its own
	// or one covering it: "Fluency in English and Korean required" under "Preferred";
	// "German required, French is a plus" keeps German required.
	strongFor := func(p int) bool {
		if mustIn[p] {
			return true
		}
		for j := range parts {
			if mustIn[j] && own[p] != niceVerdict && covers(j, p) {
				return true
			}
		}
		return false
	}
	// carriedTo is the verdict a part without its own gets from the parts that cover it:
	// a verdict before its languages covers the parts after it, one after them the parts
	// before it; a part naming no language covers both ways. Two different ones say nothing.
	carriedTo := func(i int) verdict {
		var v verdict
		for j, w := range own {
			if w == noVerdict || notNeeded[j] || !covers(j, i) {
				continue
			}
			if v != noVerdict && v != w {
				return noVerdict
			}
			v = w
		}
		return v
	}

	// A plus the sentence says without a language of its own softens "not needed" to a
	// plus: "nicht zwingend erforderlich, aber von Vorteil", "idealerweise …: Spanisch
	// oder Finnisch (kein Muss!)".
	nicePlain := false
	for i, v := range own {
		nicePlain = nicePlain || (languagesIn[i] == 0 && v == niceVerdict && !notNeeded[i])
	}

	// decidedBy is the verdict of the part right after part p when that part names no
	// language and is a bracket or follows a colon: it is said of p's languages, and beats a
	// level in p and the heading. "German (not required for this role)", "Fluent English,
	// German (would be a real plus)", "English Level Requirement: Preferred, but not obligatory".
	decidedBy := func(p int) verdict {
		next := p + 1
		if next >= len(parts) || languagesIn[next] > 0 || !(plainBracketPart[next] || afterColon[next]) {
			return noVerdict
		}
		if notNeeded[next] {
			if nicePlain {
				return niceVerdict
			}
			return notNeededVerdict
		}
		return own[next]
	}

	verdicts := make([]verdict, len(mentions))
	nicerAlternative := false
	for i, m := range mentions {
		p := m.part
		v := own[p]
		switch {
		case givenBefore.MatchString(clause[:m.start]):
			// "In addition to English, …": English is taken for granted.
			v = requiredVerdict
		case decidedBy(p) != noVerdict:
			v = decidedBy(p)
		case notNeeded[p]:
			v = notNeededVerdict
			if nicePlain {
				v = niceVerdict
			}
		case v == noVerdict && !leveled[p]:
			v = carriedTo(p)
		}
		if v == noVerdict {
			v = sectionVerdict(kind)
		}
		// A line outside the requirements that states a level of the language asks for it
		// ("Excellent written and spoken English and German" under no heading); one that only
		// mentions it ("covering the CJK (Chinese, Japanese, Korean) language tiers") doesn't.
		if v == noVerdict && kind == DutiesSection && m.stated {
			v = requiredVerdict
		}
		// Under a nice-to-have heading a level is a plus; an explicit must stays.
		if v == requiredVerdict && kind == PreferredSection && !strongFor(p) {
			v = niceVerdict
		}
		verdicts[i] = v
		nicerAlternative = nicerAlternative || (alternative[i] && v == niceVerdict)
	}
	working := workingLanguage.MatchString(clause)
	for i, m := range mentions {
		v := verdicts[i]
		// Alternatives a plus is said of are all a plus ("either French, Spanish or German a plus").
		if v == requiredVerdict && alternative[i] {
			if !nicerAlternative {
				continue
			}
			v = niceVerdict
		}
		t.add(m.code, v)
		// "Our working language is English", "English is enough": the posting's own language isn't needed.
		if v == requiredVerdict && (working || enoughAfter.MatchString(clause[m.end:])) {
			t.enough[m.code] = true
		}
	}
}

// spokenNames is the languages named in clause (the skill dictionary's
// language entries; only those with a code are told, the rest link lists:
// "Mandarin or Cantonese preferred"), leaving out country adjectives ("German
// market"). A list ending in one is all adjectives: "English and Spanish
// speaking markets".
func spokenNames(clause string) []foundSkill {
	var named []foundSkill
	for _, f := range skillWords().find(clause) {
		if f.kind == "language" {
			named = append(named, f)
		}
	}
	// A market word, "X-speaking …" or a noun after the list's last name makes adjectives
	// of the whole list ("English and Spanish speaking markets"), or leaves it unclear
	// ("Spanish/French dependent on location"); words about the language don't
	// ("German and English communicator").
	adjective := make([]bool, len(named))
	for i := len(named) - 1; i >= 0; i-- {
		adjective[i] = countryAdjective(clause, named[i]) || nounAdjective(clause, named[i]) ||
			(i+1 < len(named) && adjective[i+1] && listBetween.MatchString(clause[named[i].end:named[i+1].start]))
	}
	out := named[:0]
	for i, f := range named {
		if !adjective[i] {
			out = append(out, f)
		}
	}
	return out
}

// onlyLanguages says whether clause names languages and nothing else ("- Dutch", "English, German").
func onlyLanguages(clause string) bool {
	rest, at := "", 0
	found := skillWords().find(clause)
	for _, f := range found {
		rest += clause[at:f.start]
		at = f.end
	}
	return len(found) > 0 && onlyList.MatchString(rest+clause[at:])
}

// speakingIn says whether text says it is about speaking by a strong cue: a
// languageCue word other than the ones that as often describe something else
// ("written reports", "React Native", "verbal agreement").
func speakingIn(text string) bool {
	for _, w := range languageCue.FindAllString(text, -1) {
		if !weakCue.MatchString(w) {
			return true
		}
	}
	return false
}

// lastMatch is where r last matches text, nil if nowhere.
func lastMatch(r *regexp.Regexp, text string) []int {
	all := r.FindAllStringIndex(text, -1)
	if len(all) == 0 {
		return nil
	}
	return all[len(all)-1]
}

// spreadAlongLists marks every language of a list ("English, German and French",
// "Deutsch (muttersprachlich) und Englisch") when one of them is marked.
func spreadAlongLists(clause string, found []foundSkill, marked []bool) []bool {
	joined := func(i int) bool {
		return listBetween.MatchString(brackets.ReplaceAllString(clause[found[i].end:found[i+1].start], ""))
	}
	for i := len(found) - 2; i >= 0; i-- {
		marked[i] = marked[i] || (marked[i+1] && joined(i))
	}
	for i := 1; i < len(found); i++ {
		marked[i] = marked[i] || (marked[i-1] && joined(i-1))
	}
	return marked
}

// within says whether at falls inside one of spans.
func within(at int, spans [][]int) bool {
	for _, s := range spans {
		if at > s[0] && at < s[1] {
			return true
		}
	}
	return false
}

// sectionVerdict is what a language listed under a section without a verdict of its own is.
func sectionVerdict(kind SectionKind) verdict {
	switch kind {
	case RequirementsSection:
		return requiredVerdict
	case PreferredSection:
		return niceVerdict
	}
	return noVerdict
}

// countryAdjective says whether the language name f found in line is an
// adjective: the word after it ("German market", "German-based", "our German
// team") or before it ("mercado español", "polskim rynku").
func countryAdjective(line string, f foundSkill) bool {
	start, end := f.start, f.end
	after := nextWord(line[end:])
	if strings.EqualFold(after, "speaking") {
		// "Spanish-speaking South America", "German speaking customers": the word after
		// describes them. "(German speaking)", "German speaking and writing skills" don't.
		rest := strings.TrimLeft(line[end:], " -")
		next := nextWord(rest[len(after):])
		if next != "" && !notDescribed.MatchString(next) && !levelCue.MatchString(next) {
			return true
		}
		after = next
	}
	before := strings.TrimRight(line[:start], " ")
	if i := strings.LastIndexFunc(before, func(r rune) bool { return !isWordRune(r) }); i >= 0 {
		_, w := utf8.DecodeRuneInString(before[i:])
		before = before[i+w:]
	}
	return marketWord.MatchString(after) || marketWord.MatchString(before)
}

// nounAdjective says whether the English language name f found in line is the
// adjective of the noun after it: "our German team", "the Dutch headquarters",
// "Spanish localisation". Before a word about the language, a join or a verb
// it is the language: "English skills", "German and French", "German is".
func nounAdjective(line string, f foundSkill) bool {
	after := nextWord(line[f.end:])
	return strings.EqualFold(line[f.start:f.end], f.name) &&
		after != "" && !strings.EqualFold(after, "speaking") && !aboutTheLanguage.MatchString(after) &&
		!strings.HasPrefix(strings.TrimLeft(line[f.end:], " "), "-") && !levelAfter.MatchString(line[f.end:])
}

// nextWord is the word that starts s, after spaces and hyphens.
func nextWord(s string) string {
	s = strings.TrimLeft(s, " -")
	if i := strings.IndexFunc(s, func(r rune) bool { return !isWordRune(r) }); i >= 0 {
		return s[:i]
	}
	return s
}

func isWordRune(r rune) bool { return skillRune(r) && r != '+' && r != '#' }
