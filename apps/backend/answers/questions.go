package answers

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	spaces       = regexp.MustCompile(`[\s\p{Z}\x{FEFF}]+`)
	leadingMarks = regexp.MustCompile(`^[\s\p{Z}*]+`)
	trailing     = regexp.MustCompile(`[\s\p{Z}*:?.!,;…？：。！]+$`)

	// demographic matches equal-opportunity and personal questions (the same
	// words as DEMOGRAPHIC_RE in packages/shared/src/fill.ts).
	demographic = regexp.MustCompile(`(?i)\b(?:gender|transgender|veteran|disabilit|disabled|ethnic|hispanic|lgbt|pronoun|sexual\s+orientation|religio|marital|civil\s+partner|pregnan|maternity|national\s+origin|caste|underrepresented|under-represented|sexuality|year\s+of\s+birth|how\s+old|indigenous|aboriginal|torres\s+strait|first\s+nations|neurodiver|visible\s+minorit|(?:long[-\s]?term|health)\s+condition|caring\s+responsib|socio[-\s]?economic|type\s+of\s+school)|\b(?:races?|racial|sex|age|dob|date\s+of\s+birth|birth\s*date|latin[aox]|latine|belief\s+system|(?:religion|religious)\s+(?:or|and)\s+belief)\b`)
)

// NormalizeQuestion is the key a question is matched by: Unicode NFC, lower
// case, whitespace collapsed, no leading "*" or trailing punctuation and "*"
// required markers. "Why us?", "why  us" and "Why us: *" are one question.
func NormalizeQuestion(raw string) string {
	s := strings.ToLower(norm.NFC.String(raw))
	s = spaces.ReplaceAllString(s, " ")
	s = leadingMarks.ReplaceAllString(s, "")
	return trailing.ReplaceAllString(s, "")
}

// IsDemographic reports whether a question is a demographic or
// equal-opportunity one: those stay the person's own, never an AI app's.
func IsDemographic(question string) bool {
	return demographic.MatchString(question)
}
