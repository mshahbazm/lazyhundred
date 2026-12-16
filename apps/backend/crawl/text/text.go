// Package text holds the small pure helpers every reader uses: job HTML to
// structured plain text, entities, country names to ISO codes, values read
// loosely from JSON, and the id checks that keep junk out of URLs.
package text

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"app/crawl/fail"
)

var (
	scriptOrStyleOpen = regexp.MustCompile(`(?i)<(script|style)`)
	scriptBlock       = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	styleBlock        = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	headingOpen       = regexp.MustCompile(`(?i)<h[1-6][^>]*>`)
	itemOpen          = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	lineBreak         = regexp.MustCompile(`(?i)<br\s*/?>`)
	blockClose        = regexp.MustCompile(`(?i)</(p|div|h[1-6]|ul|ol|tr|section|article)>`)
	anyTag            = regexp.MustCompile(`<[^>]+>`)
	spaceRun          = regexp.MustCompile("[ \t ]+")
	spaceAroundBreak  = regexp.MustCompile(` *\n *`)
	emptyHeading      = regexp.MustCompile(`(?m)^## *\n`)
	manyBreaks        = regexp.MustCompile(`\n{3,}`)
)

// HTMLToText turns job-description HTML into plain text that keeps its
// structure, so our own UI can show it nicely without storing HTML: headings
// become "## ", list items "- ", paragraphs are separated by a blank line.
func HTMLToText(html string) string {
	if html == "" {
		return ""
	}
	code := html
	if scriptOrStyleOpen.MatchString(code) {
		code = styleBlock.ReplaceAllString(scriptBlock.ReplaceAllString(code, ""), "")
	}
	code = headingOpen.ReplaceAllString(code, "\n\n## ")
	code = itemOpen.ReplaceAllString(code, "\n- ")
	code = lineBreak.ReplaceAllString(code, "\n")
	code = blockClose.ReplaceAllString(code, "\n\n")
	code = anyTag.ReplaceAllString(code, "")
	s := DecodeEntities(code)
	s = spaceRun.ReplaceAllString(s, " ")
	s = spaceAroundBreak.ReplaceAllString(s, "\n")
	s = emptyHeading.ReplaceAllString(s, "") // a heading with no text
	s = manyBreaks.ReplaceAllString(s, "\n\n")
	return Trim(s)
}

var named = map[string]string{
	"amp": "&", "lt": "<", "gt": ">", "quot": `"`, "apos": "'", "nbsp": " ",
	"ndash": "–", "mdash": "—", "hellip": "…", "rsquo": "’", "lsquo": "‘", "rdquo": "”", "ldquo": "“", "bull": "•",
	"euro": "€", "pound": "£", "trade": "™", "copy": "©", "reg": "®",
}

var entity = regexp.MustCompile(`(?i)&(#x[0-9a-f]+|#\d+|[a-z]+);`)

// DecodeEntities decodes numeric entities and the named ones job HTML uses; others stay as written.
func DecodeEntities(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	return entity.ReplaceAllStringFunc(s, func(m string) string {
		e := m[1 : len(m)-1]
		if e[0] == '#' {
			hex := e[1] == 'x' || e[1] == 'X'
			digits, base := e[1:], 10
			if hex {
				digits, base = e[2:], 16
			}
			code, err := strconv.ParseInt(digits, base, 32)
			if err != nil || code <= 0 || code > 0x10ffff {
				return m
			}
			return string(rune(code))
		}
		if v, ok := named[strings.ToLower(e)]; ok {
			return v
		}
		return m
	})
}

// Str is a JSON value as trimmed text: "" for anything that isn't a non-empty string.
func Str(v any) string {
	s, _ := v.(string)
	return Trim(s)
}

// Num is a positive finite number from a JSON number or a numeric string ("85,000"); 0 otherwise.
func Num(v any) float64 {
	switch n := v.(type) {
	case float64:
		if n > 0 && n < 1e300 {
			return n
		}
	case json.Number:
		return Num(string(n))
	case int:
		return Num(float64(n))
	case string:
		f, err := strconv.ParseFloat(strings.NewReplacer(",", "", " ", "", "\t", "", "\n", "").Replace(n), 64)
		if err == nil {
			return Num(f)
		}
	}
	return 0
}

// List reads raw as a JSON list; anything else (missing, null, an object) is a
// fail.Shape naming `what`: the answer changed shape, and reading it as no
// jobs would close every stored one.
func List[T any](raw json.RawMessage, what string) ([]T, error) {
	t := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(t, "[") {
		return nil, fail.Shapef("%s is not a list", what)
	}
	var out []T
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fail.Shapef("%s: %v", what, err)
	}
	return out, nil
}

var (
	slug = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	host = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
)

// IsSlug says whether company is a valid company slug as used in job-site URLs.
func IsSlug(company string) bool { return slug.MatchString(company) }

// CheckSlug refuses a company id that isn't a slug.
func CheckSlug(company string) error {
	if !IsSlug(company) {
		return fmt.Errorf("invalid company slug: %q", company)
	}
	return nil
}

// CheckHost refuses a company id that isn't a public host name (for sites that key boards by careers host).
func CheckHost(company string) error {
	if len(company) < 4 || len(company) > 253 || !host.MatchString(company) {
		return fmt.Errorf("invalid careers host: %q", company)
	}
	return nil
}
