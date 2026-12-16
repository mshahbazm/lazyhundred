package directory

import (
	"strings"
	"unicode"
)

// The search words as a tsquery. websearch_to_tsquery('simple', …) needs each
// word spelled as the job spells it. Here every word becomes the spellings a
// job may use: its plural or singular. The words are all required (a job must
// have each one, in one spelling or another); when that finds nothing, any one
// of them will do (wordsQuery.any). There is no list of synonyms: it could
// never cover every field, and the meaning-based ranking (embedding) is what
// finds a job by what it means, not by how it is spelled.

// maxWords is how many words of a search are read; the rest are dropped.
const maxWords = 8

// noiseWords say nothing about the job: dropped from a search that has other
// words ("react developer jobs" is "react developer").
var noiseWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "for": true,
	"in": true, "at": true, "of": true, "to": true, "with": true,
	"job": true, "jobs": true, "position": true, "positions": true,
	"role": true, "roles": true, "vacancy": true, "vacancies": true,
	"opening": true, "openings": true, "hiring": true,
}

// wordsQuery is a search as tsquery text for to_tsquery('simple', …).
type wordsQuery struct {
	// all: every word, in one of its spellings.
	all string
	// title: the same, to be read against the title alone (the index on the
	// title's words, jobs_title_words_idx). Not by the A weight in the text's
	// vector: a GIN index keeps no weights, so that read every job holding the
	// word to check it (13 s for "react" on 1.26M jobs, against 12 ms).
	title string
	// any: one word is enough; the fallback when all finds nothing.
	any string
}

// parseWords is the query for the search words, false when they hold no
// word at all (nothing, or only punctuation).
func parseWords(search string) (wordsQuery, bool) {
	words := tokens(search)
	// Noise goes first, then the cut: a long sentence's "who", "with" and "and"
	// must not use up the places its real words need.
	kept := words[:0:0]
	for _, w := range words {
		if !noiseWords[w] {
			kept = append(kept, w)
		}
	}
	if len(kept) == 0 {
		// Only noise ("jobs"): search for it as it is.
		kept = words
	}
	kept = kept[:min(len(kept), maxWords)]
	if len(kept) == 0 {
		return wordsQuery{}, false
	}
	all := make([]string, len(kept))
	for i, w := range kept {
		all[i] = group(spellingsOf(w))
	}
	return wordsQuery{
		all:   strings.Join(all, " & "),
		title: strings.Join(all, " & "),
		any:   strings.Join(all, " | "),
	}, true
}

// spellingsOf are the spellings of a word: as typed, and its plural or
// singular too (developers, developer); not for short words, where an added or
// cut "s" is another word. Each spelling is a list of lexemes that must be side
// by side (one here).
func spellingsOf(w string) [][]string {
	spellings := [][]string{{w}}
	switch {
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		spellings = append(spellings, []string{w[:len(w)-1]})
	case len(w) > 2 && !strings.HasSuffix(w, "s"):
		spellings = append(spellings, []string{w + "s"})
	}
	return spellings
}

// group is the spellings as one tsquery term: ('developer' | 'developers').
func group(spellings [][]string) string {
	parts := make([]string, len(spellings))
	for i, spelling := range spellings {
		lexemes := make([]string, len(spelling))
		for j, w := range spelling {
			lexemes[j] = "'" + w + "'"
		}
		parts[i] = strings.Join(lexemes, " <-> ")
	}
	return "(" + strings.Join(parts, " | ") + ")"
}

// tokens are the lowercase words of s: letters and digits, and the "." "+"
// "#" inside a name (node.js, c++, c#). Nothing in a token can be a quote,
// a backslash or a tsquery operator, so a token is safe in single quotes.
func tokens(s string) []string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '+' && r != '#'
	})
	out := words[:0]
	for _, w := range words {
		if w = strings.Trim(w, ".+#"); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// wordsClause is the condition "the job has the search words": every word in
// one of its spellings. Words that hold nothing to search for (only noise)
// are read as typed.
func wordsClause(t tables, search string) (string, string) {
	if wq, ok := parseWords(search); ok {
		return t.j("search") + " @@ to_tsquery('simple', ?)", wq.all
	}
	return t.j("search") + " @@ websearch_to_tsquery('simple', ?)", search
}
