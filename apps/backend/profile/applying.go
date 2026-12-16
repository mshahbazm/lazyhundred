package profile

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"uuid"

	"app/api"
)

// SaveApplying patches the fields validated by the update_profile schema.
// Merge into the original document, never the limited view the app saw.
// Save checks the version again in SQL in case another client won the race.
func SaveApplying(ctx context.Context, userID uuid.UUID, changes map[string]any) (Saved, error) {
	saved, err := Find(ctx, userID)
	if err != nil {
		return Saved{}, err
	}
	version := whole(changes["version"])
	if (saved == nil && version != 0) || (saved != nil && version != saved.Version) {
		return Saved{}, api.Fail(api.VersionConflict, "Profile changed. get_profile returns the current version.")
	}
	var expected *int
	doc := map[string]any{}
	if saved != nil {
		expected = &saved.Version
		decoder := json.NewDecoder(bytes.NewReader(saved.Data))
		decoder.UseNumber()
		if err := decoder.Decode(&doc); err != nil {
			return Saved{}, err
		}
	}
	for key, value := range changes {
		switch key {
		case "version":
			continue
		case "identity", "facts", "links", "jobSearch":
			fields := object(doc[key])
			if fields == nil {
				fields = map[string]any{}
			}
			if key == "jobSearch" && fields["categories"] == nil {
				fields["categories"] = []string{}
			}
			maps.Copy(fields, object(value))
			value = fields
		case "work", "education":
			if err := prepareHistory(key, objects(value), objects(doc[key])); err != nil {
				return Saved{}, err
			}
		}
		doc[key] = value
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return Saved{}, err
	}
	return Save(ctx, userID, data, expected)
}

// CVs refer to work and education by ID. Existing IDs may be used once,
// and new entries get an ID here, just as they do on a CV import.
func prepareHistory(key string, entries, saved []map[string]any) error {
	known := map[string]bool{}
	for _, entry := range saved {
		known[str(entry["id"])] = true
	}
	for i, entry := range entries {
		field := fmt.Sprintf("%s[%d]", key, i)
		// The dashboard accepts a job with just a company, or a degree
		// without a school. Keep the other required fields on partial rows.
		if key == "work" {
			if str(entry["company"]) == "" && str(entry["title"]) == "" {
				return api.Invalid(field, "A job needs a title or company")
			}
			entry["title"] = str(entry["title"])
			entry["company"] = str(entry["company"])
			entry["isCurrent"] = entry["isCurrent"] == true
			if entry["skills"] == nil {
				entry["skills"] = []string{}
			}
			if entry["highlights"] == nil {
				entry["highlights"] = []string{}
			}
		} else {
			if str(entry["school"]) == "" && str(entry["degree"]) == "" {
				return api.Invalid(field, "Education needs a school or degree")
			}
			entry["school"] = str(entry["school"])
			entry["degree"] = str(entry["degree"])
		}
		if id, ok := entry["id"].(string); ok {
			if !known[id] {
				return api.Invalid(field+".id", "Expected a unique ID from get_profile or no ID for a new entry")
			}
			delete(known, id)
		} else {
			entry["id"] = strings.ToLower(rand.Text()[:10])
		}
		start, end := whole(entry["startYear"]), whole(entry["endYear"])
		from, to := whole(entry["startMonth"]), whole(entry["endMonth"])
		if (from > 0 && start == 0) || (to > 0 && end == 0) {
			return api.Invalid(field, "A month needs its year")
		}
		if end > 0 && (end < start || (end == start && to > 0 && to < from)) {
			return api.Invalid(field+".endYear", "End date precedes start date")
		}
		if key == "work" && entry["isCurrent"] == true && end > 0 {
			return api.Invalid(field+".endYear", "A current role has no end date")
		}
	}
	return nil
}
