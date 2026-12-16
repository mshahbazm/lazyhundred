package resumes

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The CV text with the contact details taken out (emails, phone numbers,
// links): what AI and companies may read. When in doubt about a number it is
// kept (years, date ranges, salaries). Go's regexp has no lookarounds, so the
// boundaries the patterns need are checked in code around each match.

const tlds = `com|net|org|io|dev|me|co|ai|app|info|biz|xyz|tech|site|page|link|in|pk|uk|us|ca|au|de|fr|es|it|nl|pl|pt|br|ie|eu|ae|sg|ph|ng|za|ke|mx|ar|tr|se|no|dk|fi|ch|at|be|cz|ru|ua|jp|cn|nz`

var (
	email = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*\.\p{L}{2,}`)
	// fullLink is a URL or a www. host.
	fullLink = regexp.MustCompile(`(?i)\b(?:https?://|www\.)(?:[^\s<>()"]*[^\s<>()".,;:!?'])?`)
	// bareHost is host.tld (linkedin.com, github.com…); its path is read by linkPath.
	bareHost   = regexp.MustCompile(`(?i)(?:[a-z0-9-]+\.)+(?:` + tlds + `)(?:\.[a-z]{2})?`)
	hostGoesOn = regexp.MustCompile(`^[\w.-]*\w`)
	linkPath   = regexp.MustCompile(`^/(?:[^\s<>()"]*[^\s<>()".,;:!?'])?`)
	// phone is a run that could be a phone number: digits with spaces, dots,
	// dashes or brackets, maybe a leading +.
	phone       = regexp.MustCompile(`(?:\+|\(\+?)?\d[\d \t().-]{5,}\d`)
	yearRange   = regexp.MustCompile(`^(?:19|20)\d{2}\s*-\s*(?:19|20)\d{2}$`)
	moneyBefore = regexp.MustCompile(`(?i)(?:[$€£¥₹₨]|\b(?:usd|eur|gbp|pkr|inr|rs\.?|aud|cad|aed|sar|php|ngn|salary|pay)\b)\s*[:=]?\s*$`)
	moneyAfter  = regexp.MustCompile(`(?i)^\s*(?:k\b|[$€£¥₹₨]|(?:usd|eur|gbp|pkr|inr|aud|cad|aed|sar|php|ngn)\b|/|per\b|a year|a month)`)
	spacedDash  = regexp.MustCompile(`\s-\s`)
	nonDigit    = regexp.MustCompile(`\D`)

	emptyLabel = regexp.MustCompile(`(?i)\b(?:e-?mail|phone|tel|mobile|cell|whatsapp|linkedin|github|website|portfolio|web)\s*:\s*([|•·,]|$)`)
	repeatSeps = regexp.MustCompile(`(\s*[|•·,]\s*)(?:[|•·,]\s*)+`)
	edgeSeps   = regexp.MustCompile(`^[\s|•·,]+|[\s|•·,]+$`)
	manySpaces = regexp.MustCompile(`[ \t]{2,}`)
	manyBlanks = regexp.MustCompile(`\n{3,}`)
)

// RedactContacts takes the contact details out of a CV's text, line by line;
// a line that held only contact details goes away.
func RedactContacts(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		redacted := tidy(redactLine(line))
		if strings.TrimSpace(line) != "" && redacted == "" {
			continue
		}
		out = append(out, redacted)
	}
	return strings.TrimSpace(manyBlanks.ReplaceAllString(strings.Join(out, "\n"), "\n\n"))
}

func redactLine(line string) string {
	line = email.ReplaceAllString(line, "")
	line = fullLink.ReplaceAllString(line, "")
	line = removeEach(line, bareHost, func(s string, start, end int) (int, bool) {
		if start > 0 && isWord(lastRune(s[:start])) {
			return 0, false
		}
		if hostGoesOn.MatchString(s[end:]) {
			return 0, false
		}
		return end + len(linkPath.FindString(s[end:])), true
	})
	return removeEach(line, phone, func(s string, start, end int) (int, bool) {
		if start > 0 {
			if r := lastRune(s[:start]); isWord(r) || r == '+' {
				return 0, false
			}
		}
		if end < len(s) {
			if r, _ := utf8.DecodeRuneInString(s[end:]); isWord(r) {
				return 0, false
			}
		}
		before := s[max(0, start-12):start]
		after := s[end:min(len(s), end+12)]
		return end, isPhone(s[start:end], before, after)
	})
}

// removeEach removes the matches of re that keep accepts (it may extend a
// match's end). A refused match is skipped one character on.
func removeEach(s string, re *regexp.Regexp, keep func(s string, start, end int) (int, bool)) string {
	var b strings.Builder
	copied, from := 0, 0
	for from <= len(s) {
		loc := re.FindStringIndex(s[from:])
		if loc == nil {
			break
		}
		start, end := from+loc[0], from+loc[1]
		if to, ok := keep(s, start, end); ok {
			b.WriteString(s[copied:start])
			copied, from = to, to
			continue
		}
		_, size := utf8.DecodeRuneInString(s[start:])
		from = start + max(size, 1)
	}
	b.WriteString(s[copied:])
	return b.String()
}

func isPhone(candidate, before, after string) bool {
	digits := len(nonDigit.ReplaceAllString(candidate, ""))
	switch {
	case digits < 7 || digits > 15:
		return false
	case strings.HasPrefix(candidate, "+"):
		return true
	case yearRange.MatchString(candidate): // 2019-2023
		return false
	case spacedDash.MatchString(candidate): // "250000 - 300000", "01.2019 - 03.2023": a range
		return false
	case moneyBefore.MatchString(before) || moneyAfter.MatchString(after):
		return false
	}
	return true
}

// tidy cleans up the gaps a removed detail leaves, like "Lahore |  | " or "Email: ".
func tidy(line string) string {
	line = emptyLabel.ReplaceAllString(line, "$1")
	line = repeatSeps.ReplaceAllString(line, "$1")
	line = edgeSeps.ReplaceAllString(line, "")
	return manySpaces.ReplaceAllString(line, " ")
}

func lastRune(s string) rune {
	r, _ := utf8.DecodeLastRuneInString(s)
	return r
}

func isWord(r rune) bool {
	return r == '_' || r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))
}
