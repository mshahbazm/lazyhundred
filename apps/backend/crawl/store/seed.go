package store

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"go.laravel.com/db"

	"app/crawl/job"
)

// Companies is the seed list shipped with the app (companies.json), loaded by crawl:seed.
//
//go:embed companies.json
var Companies []byte

// SeedRow is one company of the seed list (companies.json).
type SeedRow struct {
	Source          string `json:"source"`
	Company         string `json:"company"`
	Name            string `json:"name,omitempty"`
	IntervalMinutes *int   `json:"intervalMinutes,omitempty"`
}

// ParseSeed reads the seed list, refusing an unknown source, a missing company or a bad interval.
func ParseSeed(raw []byte) ([]SeedRow, error) {
	var rows []SeedRow
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, fmt.Errorf("seed: expected a JSON array of companies: %w", err)
	}
	known := map[string]bool{}
	for _, a := range job.AllATS {
		known[string(a)] = true
	}
	for i, r := range rows {
		if !known[r.Source] {
			return nil, fmt.Errorf("seed row %d: unknown source %q", i, r.Source)
		}
		if r.Company == "" {
			return nil, fmt.Errorf("seed row %d: missing company", i)
		}
		if r.IntervalMinutes != nil && *r.IntervalMinutes < 5 {
			return nil, fmt.Errorf("seed row %d: intervalMinutes must be a whole number ≥ 5", i)
		}
	}
	return rows, nil
}

// casedSlugs are the ATSs whose feed ids keep their case (the feeds unique index is on lower(slug) for the rest).
var casedSlugs = map[string]bool{string(job.Workday): true, string(job.Oracle): true}

// SeedFeeds upserts by (source, slug). A new feed is due at once; an existing
// one keeps its schedule, status and employer and only takes the seed's name/interval.
// A seed row "Canva" updates the stored "canva" outside the cased ATSs.
func SeedFeeds(ctx context.Context, rows []SeedRow) (added, updated int, err error) {
	key := func(source, slug string) string {
		if !casedSlugs[source] {
			slug = strings.ToLower(slug)
		}
		return source + ":" + slug
	}
	stored := map[string]string{}
	var srcs, lowered []string
	seenSrc, seenLow := map[string]bool{}, map[string]bool{}
	for _, r := range rows {
		if casedSlugs[r.Source] {
			continue
		}
		if !seenSrc[r.Source] {
			seenSrc[r.Source] = true
			srcs = append(srcs, r.Source)
		}
		if l := strings.ToLower(r.Company); !seenLow[l] {
			seenLow[l] = true
			lowered = append(lowered, l)
		}
	}
	if len(srcs) > 0 && len(lowered) > 0 {
		type feed struct {
			Source string `db:"source"`
			Slug   string `db:"slug"`
		}
		found, err := db.Select[feed](ctx, "select source, slug from crawl.feeds where source in (?) and lower(slug) in (?)", db.In(srcs), db.In(lowered))
		if err != nil {
			return 0, 0, err
		}
		for _, f := range found {
			stored[key(f.Source, f.Slug)] = f.Slug
		}
	}
	// One row per feed (ON CONFLICT can't touch a row twice in one statement), spelled as stored; the last wins.
	at := map[string]int{}
	var unique []SeedRow
	for _, r := range rows {
		k := key(r.Source, r.Company)
		if s, ok := stored[k]; ok {
			r.Company = s
		}
		if i, ok := at[k]; ok {
			unique[i] = r
			continue
		}
		at[k] = len(unique)
		unique = append(unique, r)
	}
	for i := 0; i < len(unique); i += chunk {
		part := unique[i:min(i+chunk, len(unique))]
		b, _ := json.Marshal(part)
		inserted, err := db.Select[bool](ctx, `insert into crawl.feeds (source, slug, name, interval_minutes, found_via)
			select r.source, r.company, r.name, r."intervalMinutes", 'seed'
			from jsonb_to_recordset(?::jsonb) as r(source text, company text, name text, "intervalMinutes" int)
			on conflict (source, slug) do update set name = coalesce(excluded.name, crawl.feeds.name),
				interval_minutes = excluded.interval_minutes, updated_at = now()
			returning (xmax = 0)`, string(b))
		if err != nil {
			return added, updated, err
		}
		for _, ins := range inserted {
			if ins {
				added++
			} else {
				updated++
			}
		}
	}
	return added, updated, nil
}
