package company

import (
	"context"
	"strings"
	"uuid"

	"go.laravel.com/db"

	"app/pg"
)

// SQL for how a company is shown, written over a table alias (e for
// app.employers, f for crawl.feeds), so every reader (the data API, the admin
// area, the job directory) names and places a company the same way.

// CountrySQL is where a company is based: its own stated address (the
// homepage) when it gives one, else what the crawler worked out from its jobs.
func CountrySQL(e string) string {
	return "coalesce(" + e + ".address->>'addressCountry', " + e + ".hq_country)"
}

// CitySQL is the city that goes with CountrySQL's country.
func CitySQL(e string) string {
	return strings.NewReplacer("e.", e+".").Replace(`case
  when e.address->>'addressCountry' is null then e.hq_city
  when e.address->>'addressCountry' = e.hq_country then coalesce(e.address->>'addressLocality', e.hq_city)
  else e.address->>'addressLocality' end`)
}

// TidyBoardIDSQL is a board id made readable, for a board nobody named: the
// ATS's host prefix and anything after the first part cut
// ("recruiting2:tel1006/2fcb…" → "Tel1006", "notion-labs" → "Notion Labs").
func TidyBoardIDSQL(slug string) string {
	return `initcap(regexp_replace(split_part(regexp_replace(` + slug + `, '^[a-z0-9]+:', '', 'i'), '/', 1), '[-_]+', ' ', 'g'))`
}

// guid marks an id inside a name: no company is called that.
const guid = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

// NameSQL is what we call an employer. A name that is exactly one of its
// boards' ids (the crawler names a new employer so when nothing gives a name)
// is never shown as is: the board's own name, else its website's name, else
// the id made readable. Null when e is a left join that found nothing.
func NameSQL(e string) string {
	return `coalesce((
    select coalesce(nullif(b.name, b.slug), initcap(split_part(` + e + `.website, '.', 1)), ` + TidyBoardIDSQL("b.slug") + `)
    from crawl.feeds b where b.employer_id = ` + e + `.id and b.slug = ` + e + `.name limit 1
  ),
  case when ` + e + `.name ~* '` + guid + `' then coalesce(initcap(split_part(` + e + `.website, '.', 1)), ` + TidyBoardIDSQL(e+".name") + `) end,
  ` + e + `.name)`
}

// ChangedAtSQL is when anything a data buyer keeps about a company last
// changed. The enricher's writes leave updated_at alone, so its stamps count
// too. The same expression as employers_changed_idx, so the order reads it.
func ChangedAtSQL(e string) string {
	return "greatest(" + e + ".updated_at, " + e + ".facts_at, " + e + ".homepage_read_at, " + e + ".industry_at)"
}

// Shown is the industry as readers see it: "other" is stored (the model found
// nothing fitting: not asked again) but says nothing, so it shows as unknown.
func Shown(industry *Industry) *Industry {
	if industry == nil || *industry == "other" {
		return nil
	}
	return industry
}

// maxMergeHops bounds following merges (a merged-into company merged again).
const maxMergeHops = 20

// Resolve maps each id to the company it stands for now: a merged-away id
// (crawl.employer_merges) finds the company it was folded into, so an id a
// client kept from before a merge still works. Unknown ids map to themselves.
func Resolve(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	now := make(map[uuid.UUID]uuid.UUID, len(ids))
	for _, id := range ids {
		now[id] = id
	}
	for range maxMergeHops {
		targets := pg.UUIDs{}
		seen := map[uuid.UUID]bool{}
		for _, t := range now {
			if !seen[t] {
				seen[t] = true
				targets = append(targets, t)
			}
		}
		if len(targets) == 0 {
			break
		}
		type merge struct {
			FromID uuid.UUID `db:"from_id"`
			IntoID uuid.UUID `db:"into_id"`
		}
		// The latest merge of each target that no longer exists.
		merges, err := db.Select[merge](ctx, `
			select distinct on (m.from_id) m.from_id, m.into_id
			from crawl.employer_merges m
			where m.from_id = any(?::uuid[])
			  and not exists (select 1 from app.employers e where e.id = m.from_id)
			order by m.from_id, m.created_at desc`, targets)
		if err != nil {
			return nil, err
		}
		if len(merges) == 0 {
			break
		}
		into := make(map[uuid.UUID]uuid.UUID, len(merges))
		for _, m := range merges {
			into[m.FromID] = m.IntoID
		}
		for id, target := range now {
			if next, ok := into[target]; ok {
				now[id] = next
			}
		}
	}
	return now, nil
}

// ResolveOne is Resolve for one id.
func ResolveOne(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	got, err := Resolve(ctx, []uuid.UUID{id})
	if err != nil {
		return id, err
	}
	return got[id], nil
}
