package profile

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"app/crawl/job"
	"app/crawl/rules"
	"app/crawl/text"
	"app/pg"
)

// Columns are the profile's summary columns (what the admin pages list),
// worked out from the saved document on every save. The document is read
// loosely (a map, not Profile): older and half-filled profiles are normal,
// and a field of the wrong type is simply left out.
type Columns struct {
	Headline        *string
	Country         *string
	City            *string
	YearsExperience *float64
	Skills          pg.Strings
	Categories      pg.Strings
	OpenToWork      bool
}

// DeriveColumns works out the summary columns from a profile document.
func DeriveColumns(doc map[string]any, now time.Time) Columns {
	identity := object(doc["identity"])
	facts := object(doc["facts"])
	work := objects(doc["work"])

	var skills []string
	for _, s := range objects(doc["skills"]) {
		skills = append(skills, str(s["name"]))
	}
	for _, w := range work {
		for _, s := range anyList(w["skills"]) {
			skills = append(skills, str(s))
		}
	}

	var categories []string
	for _, w := range work {
		if c := rules.CategoryFrom(str(w["title"]), "", rules.JobParts{}); c != "" && c != job.Other {
			categories = appendNew(categories, string(c))
		}
	}

	cols := Columns{
		Headline:        nonEmpty(str(doc["headline"])),
		City:            nonEmpty(str(identity["city"])),
		YearsExperience: YearsOfExperience(work, now),
		Skills:          pg.Strings(orEmpty(uniqueLower(skills))),
		Categories:      pg.Strings(orEmpty(categories)),
		OpenToWork:      facts["openToWork"] != false,
	}
	if code := text.CountryCode(str(identity["country"])); code != "" {
		cols.Country = &code
	}
	return cols
}

// YearsOfExperience is the years worked, counting overlapping jobs once, to
// one decimal; nil when no job has a start year.
func YearsOfExperience(work []map[string]any, now time.Time) *float64 {
	nowMonth := now.UTC().Year()*12 + int(now.UTC().Month()) - 1
	var spans [][2]int
	for _, w := range work {
		startYear := whole(w["startYear"])
		if startYear == 0 {
			continue
		}
		start := startYear*12 + max(whole(w["startMonth"]), 1) - 1
		end := nowMonth
		if endYear := whole(w["endYear"]); w["isCurrent"] != true && endYear != 0 {
			endMonth := whole(w["endMonth"])
			if endMonth == 0 {
				endMonth = 12
			}
			end = endYear*12 + endMonth - 1
		}
		if end >= start {
			spans = append(spans, [2]int{start, min(end, nowMonth)})
		}
	}
	if len(spans) == 0 {
		return nil
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	months := 0
	cur := spans[0]
	for _, s := range spans[1:] {
		if s[0] <= cur[1]+1 {
			cur[1] = max(cur[1], s[1])
			continue
		}
		months += cur[1] - cur[0] + 1
		cur = s
	}
	months += cur[1] - cur[0] + 1
	years := math.Round(float64(months)/12*10) / 10
	return &years
}

func object(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func objects(v any) []map[string]any {
	var out []map[string]any
	for _, item := range anyList(v) {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func anyList(v any) []any {
	list, _ := v.([]any)
	return list
}

func str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func whole(v any) int {
	n, _ := v.(float64)
	return int(n)
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func uniqueLower(values []string) []string {
	var out []string
	for _, v := range values {
		if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
			out = appendNew(out, v)
		}
	}
	return out
}

func appendNew(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}
