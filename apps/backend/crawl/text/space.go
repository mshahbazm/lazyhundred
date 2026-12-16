package text

import (
	"regexp"
	"strings"
)

// IsSpace is JavaScript's \s: what the TypeScript crawler's trims and
// whitespace rules matched, which is wider than Go's (no-break and
// typographic spaces, the line separators, the byte-order mark).
func IsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0x00a0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// Trim trims as JavaScript's String.prototype.trim does.
func Trim(s string) string { return strings.TrimFunc(s, IsSpace) }

// SpaceClass is JavaScript's \s as a Go regexp character class body, for patterns like `[`+SpaceClass+`]+`.
const SpaceClass = `\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// SpaceRun matches a run of JavaScript whitespace.
var SpaceRun = regexp.MustCompile(`[` + SpaceClass + `]+`)
