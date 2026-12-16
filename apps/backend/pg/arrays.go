// Package pg holds Postgres column types the framework has no type for:
// arrays (text[], uuid[]), read and written as Go slices.
package pg

import (
	"database/sql/driver"
	"fmt"
	"strings"
	"sync"
	"uuid"

	"github.com/jackc/pgx/v5/pgtype"
)

// maps decode Postgres's array forms. A pgtype.Map caches scan plans and isn't
// safe to share between goroutines, so each scan borrows one.
var maps = sync.Pool{New: func() any { return pgtype.NewMap() }}

// scanTexts reads any array value as its elements' text.
func scanTexts(src any) ([]string, error) {
	m := maps.Get().(*pgtype.Map)
	defer maps.Put(m)
	var out []string
	err := m.SQLScanner(&out).Scan(src)
	return out, err
}

// Strings is a text[] column. NULL reads as an empty slice, and an empty
// slice writes '{}', never NULL: our array columns are all not null.
type Strings []string

// Scan reads a text[] value.
func (s *Strings) Scan(src any) error {
	out, err := scanTexts(src)
	if err != nil {
		return fmt.Errorf("pg.Strings: %w", err)
	}
	*s = Strings(out)
	if *s == nil {
		*s = Strings{}
	}
	return nil
}

// Value writes the array literal, every element quoted.
func (s Strings) Value() (driver.Value, error) {
	return literal(s), nil
}

// UUIDs is a uuid[] column.
type UUIDs []uuid.UUID

// Scan reads a uuid[] value.
func (u *UUIDs) Scan(src any) error {
	texts, err := scanTexts(src)
	if err != nil {
		return fmt.Errorf("pg.UUIDs: %w", err)
	}
	out := make(UUIDs, 0, len(texts))
	for _, text := range texts {
		id, err := uuid.Parse(text)
		if err != nil {
			return fmt.Errorf("pg.UUIDs: %w", err)
		}
		out = append(out, id)
	}
	*u = out
	return nil
}

// Value writes the array literal.
func (u UUIDs) Value() (driver.Value, error) {
	texts := make([]string, len(u))
	for i, id := range u {
		texts[i] = id.String()
	}
	return literal(texts), nil
}

func literal(elements []string) string {
	var b strings.Builder
	b.WriteByte('{')
	for i, e := range elements {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(e))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String()
}
