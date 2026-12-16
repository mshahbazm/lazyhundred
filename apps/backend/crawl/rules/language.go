package rules

// Which language a posting is written in (ISO 639-1), from its words alone.
//
// Japanese, Chinese, Korean and a few more are told by their script; the rest
// by how many of each language's most common little words the text uses. A
// word several languages share counts for each of them a little (1/n), so the
// distinctive ones ("und", "och", "você") decide. Short text, or two languages
// too close to call (an English posting with a German EEO block), stays "".

import (
	"sort"
	"strings"
	"unicode"
)

// The commonest function words of each language, lower-case.
var stopwords = map[string]string{
	"en": "the and of to in you with for our we will is are your this that be as on have an or at by from who what about can",
	"de": "und der die das mit für wir sie ist ein eine zu von auf den dem bei oder nicht sich auch im uns unser unsere unseren du dich dein deine deinen bist werden über wie",
	"fr": "le la les des et est une pour dans nous vous avec du sur au aux votre vos nos qui que être ce cette par sont en un ou plus notre",
	"es": "el la los las y de en que con para por una del nuestro nuestra tu es se al como más un te nuestros tus sus su o",
	"pt": "o os a as e de do da dos das em no na com para um uma você não nosso nossa são é ao pelo pela nos ou seu sua",
	"it": "il lo gli le e di del della che per con una un sono nel nella è siamo nostro nostra alla dei delle anche ti tuo tua o",
	"nl": "de het een en van voor met je jij wij we zijn is op te in ons onze bij niet ook naar als jouw wat heb",
	"pl": "i w z na do się jest oraz dla nie że jak o od po który która które będzie pracy będziesz twoje",
	"sv": "och att det som en är för med på av till vi du har inte om den ett våra vår oss dig din kommer hos",
	"da": "og at det som en er for med på til vi du har ikke om den et din vil hos skal af vores jeres dig mig sig efter nogle noget hvad gennem meget arbejde opgaver ansøgning virksomhed hjælpe mulighed",
	"no": "og at det som en er for med på til vi du har ikke om den et din vil hos skal av våre deg meg seg etter noen noe hva gjennom mye arbeid oppgaver søknad bedrift hjelpe mulighet",
	"fi": "ja on että se ei ole olla sekä kanssa tai myös meidän sinä sinulla voit joka jossa haemme kokemusta olet",
}

type langWeight struct {
	lang   string
	weight float64
}

// Enough little words to judge, and how far ahead the winner must be.
const (
	minLangScore = 6
	minLangLead  = 1.5
)

var scandinavianLangs = []string{"sv", "da", "no"}

// The order the lists were written in: shared words list their languages in it, and it breaks ties.
var langOrder = []string{"en", "de", "fr", "es", "pt", "it", "nl", "pl", "sv", "da", "no", "fi"}

var (
	langWeights = map[string][]langWeight{} // word → languages, shared words 1/n each
	ownWord     = map[string]string{}       // word → the one Scandinavian language whose list has it
)

func init() {
	langs := map[string][]string{}
	for _, lang := range langOrder {
		seen := map[string]bool{}
		for _, w := range strings.Fields(stopwords[lang]) {
			if !seen[w] {
				seen[w] = true
				langs[w] = append(langs[w], lang)
			}
		}
	}
	for w, ls := range langs {
		for _, l := range ls {
			langWeights[w] = append(langWeights[w], langWeight{l, 1 / float64(len(ls))})
		}
	}
	scand := map[string][]string{}
	for _, lang := range scandinavianLangs {
		seen := map[string]bool{}
		for _, w := range strings.Fields(stopwords[lang]) {
			if !seen[w] {
				seen[w] = true
				scand[w] = append(scand[w], lang)
			}
		}
	}
	for w, ls := range scand {
		if len(ls) == 1 {
			ownWord[w] = ls[0]
		}
	}
}

// letterWords are the runs of letters in s, lower-cased.
func letterWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) })
}

type scored struct {
	lang  string
	score float64
}

// ranked sorts scores high to low; ties keep the order languages were first scored in.
func ranked(scores map[string]float64, order []string) []scored {
	out := make([]scored, 0, len(order))
	for _, l := range order {
		out = append(out, scored{l, scores[l]})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	return out
}

// LanguageOf is the ISO 639-1 code of the language text is written in, or "".
func LanguageOf(s string) string {
	sample := firstUnits(s, 4000)
	if lang := byScript(sample); lang != "" {
		return lang
	}
	scores := map[string]float64{}
	var order []string
	for _, word := range letterWords(sample) {
		for _, lw := range langWeights[word] {
			if _, seen := scores[lw.lang]; !seen {
				order = append(order, lw.lang)
			}
			scores[lw.lang] += lw.weight
		}
	}
	r := ranked(scores, order)
	if len(r) == 0 || r[0].score < minLangScore {
		return ""
	}
	// Swedish, Danish and Norwegian share most little words, so close scores
	// between them are settled by the words only one of the three uses.
	if len(r) > 1 && contains(scandinavianLangs, r[0].lang) && contains(scandinavianLangs, r[1].lang) {
		return scandinavian(sample)
	}
	if len(r) > 1 && r[0].score < r[1].score*minLangLead {
		return ""
	}
	return r[0].lang
}

func scandinavian(sample string) string {
	counts := map[string]float64{}
	var order []string
	for _, word := range letterWords(sample) {
		if lang, ok := ownWord[word]; ok {
			if _, seen := counts[lang]; !seen {
				order = append(order, lang)
			}
			counts[lang]++
		}
	}
	r := ranked(counts, order)
	if len(r) == 0 || r[0].score < 3 || (len(r) > 1 && r[0].score < r[1].score*minLangLead) {
		return ""
	}
	return r[0].lang
}

// byScript names the language when one script makes up a good part of the letters.
func byScript(s string) string {
	var letters, kana, han, cyrillic, arabic int
	var hangul, thai, greek, georgian, hebrew int
	var uk, ru, urdu, persian int
	for _, r := range s {
		if !unicode.IsLetter(r) {
			continue
		}
		letters++
		switch {
		case unicode.Is(unicode.Hiragana, r), unicode.Is(unicode.Katakana, r):
			kana++
		case unicode.Is(unicode.Han, r):
			han++
		case unicode.Is(unicode.Hangul, r):
			hangul++
		case unicode.Is(unicode.Thai, r):
			thai++
		case unicode.Is(unicode.Greek, r):
			greek++
		case unicode.Is(unicode.Georgian, r):
			georgian++
		case unicode.Is(unicode.Hebrew, r):
			hebrew++
		case unicode.Is(unicode.Cyrillic, r):
			cyrillic++
		case unicode.Is(unicode.Arabic, r):
			arabic++
		}
		switch {
		case strings.ContainsRune("іїєґІЇЄҐ", r):
			uk++
		case strings.ContainsRune("ыэЫЭ", r): // not ъ: Bulgarian writes it too
			ru++
		case strings.ContainsRune("ےٹڈڑں", r):
			urdu++
		case strings.ContainsRune("پچژگک", r):
			persian++
		}
	}
	if letters < 50 {
		return ""
	}
	share := func(n int) bool { return float64(n)/float64(letters) > 0.3 }
	// CJK letters carry a word each, so a third of the letters is plenty.
	if kana >= 20 && share(kana+han) {
		return "ja"
	}
	if share(han) {
		return "zh"
	}
	for _, one := range []struct {
		n    int
		lang string
	}{{hangul, "ko"}, {thai, "th"}, {greek, "el"}, {georgian, "ka"}, {hebrew, "he"}} {
		if share(one.n) {
			return one.lang
		}
	}
	// Cyrillic: Ukrainian and Russian each have letters the other lacks; other Cyrillic stays unknown.
	if share(cyrillic) {
		switch {
		case uk > ru*3:
			return "uk"
		case ru > uk*3:
			return "ru"
		}
		return ""
	}
	// Arabic script: Urdu has letters Arabic lacks; Persian shares most of them, so a mix stays unknown.
	if share(arabic) {
		if urdu >= 3 {
			return "ur"
		}
		if persian == 0 {
			return "ar"
		}
	}
	return ""
}

// firstUnits is s cut to n UTF-16 code units, as JavaScript's slice counts.
func firstUnits(s string, n int) string {
	units := 0
	for i, r := range s {
		w := 1
		if r > 0xffff {
			w = 2
		}
		if units+w > n {
			return s[:i]
		}
		units += w
	}
	return s
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
