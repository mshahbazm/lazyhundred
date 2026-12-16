// Package tasks is the named, typed AI helpers features call. A feature calls
// a task, never generate directly. Each task builds its input (JSON data,
// never instructions), names its prompt and output schema, and adds a check
// for our own rules (a broken answer is retried once with the reason). Code
// enforces what the prompt asks (clamping, truth rebuilds), never the model alone.
package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf16"
)

// ErrInvalid: the input can't be worked on (no job text, no work history).
// Features answer VALIDATION_FAILED with the wrapped message.
var ErrInvalid = errors.New("invalid input")

// inputJSON is the data a prompt reads, as compact JSON. HTML characters stay
// as they are: escaping them only costs tokens.
func inputJSON(v any) (string, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(b.String(), "\n"), nil
}

// clip cuts s to at most n characters (runes, never splitting one).
func clip(s string, n int) string {
	i := 0
	for pos := range s {
		if i == n {
			return s[:pos]
		}
		i++
	}
	return s
}

// textLength is s's length as a browser counts it for maxlength (UTF-16 units).
func textLength(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// looseKey is how names and options are compared: ignoring case and spacing.
func looseKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// nonBlank is the lines trimmed, without empty ones.
func nonBlank(lines []string) []string {
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
