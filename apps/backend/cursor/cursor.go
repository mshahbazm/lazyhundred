// Package cursor pages a list by where the last row stood in its order, never
// by offset. A cursor is opaque to clients: base64url of the last row's sort
// key, the same text the TypeScript API wrote, so a cursor a data buyer holds
// keeps working across the move.
//
//	after, err := cursor.Decode(q.Cursor)        // nil on page 1
//	where "(created_at, id) < (?, ?)"              // with after.At, after.ID
//	order by created_at desc, id desc limit n+1
//	items, next := cursor.Trim(rows, n, func(r Row) cursor.Key { return cursor.Key{At: r.CreatedAt, ID: r.ID} })
//
// Exact because every timestamp column holds milliseconds (timestamptz(3)),
// which the cursor keeps: no row is skipped or repeated.
package cursor

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/web"
)

// Key is a row's place in a list ordered by (a time, id).
type Key struct {
	At time.Time
	ID uuid.UUID
}

// CountKey is a row's place in a list ordered by (a count, id), largest
// first (the admin area's companies by open jobs).
type CountKey struct {
	N  int64
	ID uuid.UUID
}

// countPrefix starts a count cursor, so one from a time-ordered list is
// refused rather than misread (base64url never holds a dot).
const countPrefix = "n."

// isoMillis is how the TypeScript API wrote a time (Date.toISOString).
const isoMillis = "2006-01-02T15:04:05.000Z"

// Encode makes the cursor for the row after key.
func Encode(key Key) string {
	raw, _ := json.Marshal([]string{key.At.UTC().Format(isoMillis), key.ID.String()})
	return base64.RawURLEncoding.EncodeToString(raw)
}

// Decode reads a cursor; nil for none. A cursor that isn't one of ours is a
// validation error on the field "cursor" (a 400, never a 500).
func Decode(text string) (*Key, error) {
	if text == "" {
		return nil, nil
	}
	var parts []string
	if err := decodeJSON(text, &parts); err != nil || len(parts) != 2 {
		return nil, Invalid()
	}
	at, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil || at.Year() < 1 || at.Year() > 9999 {
		return nil, Invalid()
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		return nil, Invalid()
	}
	return &Key{At: at, ID: id}, nil
}

// DecodeOrFirst is Decode for a dashboard page, whose cursor comes from the
// address: one that doesn't read is the first page (it is cleared, so the
// page reports itself as the first). The API refuses it instead (Decode).
func DecodeOrFirst(text *string) *Key {
	key, err := Decode(*text)
	if err != nil {
		*text = ""
	}
	return key
}

// DecodeCountOrFirst is DecodeOrFirst for a count order.
func DecodeCountOrFirst(text *string) *CountKey {
	key, err := DecodeCount(*text)
	if err != nil {
		*text = ""
	}
	return key
}

// EncodeCount makes the cursor for the row after key in a count order.
func EncodeCount(key CountKey) string {
	raw, _ := json.Marshal([]any{key.N, key.ID.String()})
	return countPrefix + base64.RawURLEncoding.EncodeToString(raw)
}

// DecodeCount reads a count cursor; nil for none.
func DecodeCount(text string) (*CountKey, error) {
	if text == "" {
		return nil, nil
	}
	rest, ok := strings.CutPrefix(text, countPrefix)
	if !ok {
		return nil, Invalid()
	}
	var parts []json.RawMessage
	if err := decodeJSON(rest, &parts); err != nil || len(parts) != 2 {
		return nil, Invalid()
	}
	var n int64
	var id string
	if json.Unmarshal(parts[0], &n) != nil || json.Unmarshal(parts[1], &id) != nil {
		return nil, Invalid()
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return nil, Invalid()
	}
	return &CountKey{N: n, ID: parsed}, nil
}

// Trim takes rows fetched with limit+1, keeps limit, and makes the next
// cursor from the last kept row; nil on the last page.
func Trim[T any](rows []T, limit int, key func(T) Key) ([]T, *string) {
	if len(rows) <= limit {
		return rows, nil
	}
	rows = rows[:limit]
	next := Encode(key(rows[len(rows)-1]))
	return rows, &next
}

// TrimCount is Trim for a count-ordered list.
func TrimCount[T any](rows []T, limit int, key func(T) CountKey) ([]T, *string) {
	if len(rows) <= limit {
		return rows, nil
	}
	rows = rows[:limit]
	next := EncodeCount(key(rows[len(rows)-1]))
	return rows, &next
}

// Invalid is the error for a cursor that isn't one of ours.
func Invalid() error {
	return &web.InputError{Fields: validation.Errors{{Field: "cursor", Messages: []string{"Invalid cursor"}}}}
}

func decodeJSON(text string, into any) error {
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(text, "="))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}
