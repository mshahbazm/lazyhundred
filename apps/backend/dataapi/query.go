package dataapi

import (
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// reader reads a buyer's query string strictly: a value we can't read is a
// VALIDATION_FAILED naming the field, never silently dropped (a buyer's sync
// must not quietly widen). Lists come as `?a=x,y` or `?a=x&a=y`.
type reader struct {
	values url.Values
	errs   validation.Errors
}

func newReader(values url.Values) *reader { return &reader{values: values} }

func (q *reader) fail(field, message string) {
	q.errs = append(q.errs, validation.FieldError{Field: field, Messages: []string{message}})
}

// err is the input error to answer with, or nil.
func (q *reader) err() error {
	if len(q.errs) == 0 {
		return nil
	}
	return &web.InputError{Fields: q.errs}
}

func (q *reader) text(name string) string { return strings.TrimSpace(q.values.Get(name)) }

// list is every value given for name, split on commas; nil when absent.
func (q *reader) list(name string, max int) []string {
	raw, ok := q.values[name]
	if !ok {
		return nil
	}
	var out []string
	for _, v := range raw {
		for part := range strings.SplitSeq(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				out = append(out, part)
			}
		}
	}
	if len(out) == 0 || len(out) > max {
		q.fail(name, "Give between 1 and "+strconv.Itoa(max)+" values")
		return nil
	}
	return out
}

// oneOf is list with every value from allowed.
func oneOf[T ~string](q *reader, name string, allowed []T) []string {
	values := q.list(name, len(allowed))
	for _, v := range values {
		if !slices.Contains(allowed, T(v)) {
			q.fail(name, "Unknown value "+strconv.Quote(v))
			return nil
		}
	}
	return values
}

var twoLetters = regexp.MustCompile(`^[A-Za-z]{2}$`)
var threeLetters = regexp.MustCompile(`^[A-Za-z]{3}$`)

// countries is a list of ISO alpha-2 codes, upper case.
func (q *reader) countries(name string) []string {
	values := q.list(name, 50)
	for i, v := range values {
		if !twoLetters.MatchString(v) {
			q.fail(name, "Use two-letter country codes")
			return nil
		}
		values[i] = strings.ToUpper(v)
	}
	return values
}

func (q *reader) currency(name string) string {
	v := q.text(name)
	if v != "" && !threeLetters.MatchString(v) {
		q.fail(name, "Use a three-letter currency code")
		return ""
	}
	return strings.ToUpper(v)
}

func (q *reader) uuids(name string) []uuid.UUID {
	values := q.list(name, 50)
	out := make([]uuid.UUID, 0, len(values))
	for _, v := range values {
		id, err := uuid.Parse(v)
		if err != nil {
			q.fail(name, "Use company ids")
			return nil
		}
		out = append(out, id)
	}
	return out
}

// boolean is true/false/1/0 exactly; nil when absent.
func (q *reader) boolean(name string) *bool {
	switch q.text(name) {
	case "":
		return nil
	case "true", "1":
		return new(true)
	case "false", "0":
		return new(false)
	}
	q.fail(name, "Use true or false")
	return nil
}

// since is an ISO date (midnight UTC) or date-time with its offset; nil when absent.
func (q *reader) since(name string) *time.Time {
	v := q.text(name)
	if v == "" {
		return nil
	}
	at, err := time.Parse(time.RFC3339Nano, v)
	if err != nil {
		at, err = time.Parse(time.DateOnly, v)
	}
	if err != nil || at.Year() < 2000 || at.Year() > 9999 {
		q.fail(name, "Use an ISO date or date-time after 2000, e.g. 2026-12-01T00:00:00Z")
		return nil
	}
	return &at
}

// number is a positive number up to max; nil when absent.
func (q *reader) number(name string, max float64) *float64 {
	v := q.text(name)
	if v == "" {
		return nil
	}
	n, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(n) || n <= 0 || n > max {
		q.fail(name, "Use a positive number")
		return nil
	}
	return &n
}

// limit is the page size: 1–500, 100 when absent.
func (q *reader) limit() int {
	v := q.text("limit")
	if v == "" {
		return 100
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 500 {
		q.fail("limit", "Use a whole number from 1 to 500")
		return 100
	}
	return n
}

func (q *reader) cursorText() string {
	v := q.text("cursor")
	if len(v) > 200 {
		q.fail("cursor", "Invalid cursor")
		return ""
	}
	return v
}
