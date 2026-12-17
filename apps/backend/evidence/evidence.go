// Package evidence is how a Pro person fills a gap the fit check found: they
// say in their own words what they did, our AI (tasks.AddExperience) turns it
// into one bullet, and it is saved on the experience it belongs to, or on the
// profile's highlights when it is tied to no job. Their words are the only
// source; they can edit or remove the bullet on the profile page.
package evidence

import (
	"context"
	"encoding/json"
	"strings"

	"app/ai"
	"app/ai/generate"
	"app/ai/tasks"
	"app/api"
	"app/limits"
	"app/models"
	"app/plans"
	"app/profile"
	"app/services"
)

// Cap is Pro only: Free is 0, so a free account gets FORBIDDEN before any AI cost.
var Cap = limits.Daily{Bucket: "ai.evidence", Free: 0, Paid: plans.All[plans.Pro].DailyPolishes}

// Added is what was saved and where ("" WorkID: the profile's highlights).
type Added struct {
	WorkID string
	Bullet string
}

// Add saves one bullet for what the person said about gap. where is
// tasks.WhereAuto, tasks.WhereGeneral or one of their experience ids.
func Add(ctx context.Context, user *models.User, gap, said, where string) (Added, error) {
	if err := Cap.Spend(ctx, user); err != nil {
		return Added{}, err
	}
	g, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		return Added{}, err
	}
	saved, err := profile.Find(ctx, user.ID)
	if err != nil {
		return Added{}, err
	}
	if saved == nil {
		return Added{}, api.Invalid("profile", "Fill in your profile first")
	}
	p, err := ai.DecodeProfile(saved.Data)
	if err != nil {
		return Added{}, err
	}
	exp, err := tasks.AddExperience(ctx, g, generate.ForUser(user.ID.String(), map[string]any{"for": "add_experience"}), p, gap, said, where)
	if err != nil {
		return Added{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(saved.Data, &doc); err != nil {
		return Added{}, err
	}
	if !place(doc, exp) {
		return Added{}, api.Invalid("profile", "That experience is no longer in your profile")
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return Added{}, err
	}
	if _, err := profile.Save(ctx, user.ID, data, &saved.Version); err != nil {
		return Added{}, err
	}
	return Added{WorkID: exp.WorkID, Bullet: exp.Bullet}, nil
}

// place appends the bullet (and any tools) to the document: false when the job is gone.
func place(doc map[string]any, exp tasks.Experience) bool {
	if exp.WorkID == "" {
		doc["highlights"] = appendUnique(doc["highlights"], exp.Bullet)
		return true
	}
	work, _ := doc["work"].([]any)
	for _, w := range work {
		entry, _ := w.(map[string]any)
		if entry == nil || entry["id"] != exp.WorkID {
			continue
		}
		entry["highlights"] = appendUnique(entry["highlights"], exp.Bullet)
		for _, s := range exp.Skills {
			entry["skills"] = appendUnique(entry["skills"], s)
		}
		return true
	}
	return false
}

// appendUnique adds s to a JSON list of strings unless it is there (ignoring case).
func appendUnique(list any, s string) []any {
	items, _ := list.([]any)
	for _, it := range items {
		if v, ok := it.(string); ok && strings.EqualFold(v, s) {
			return items
		}
	}
	return append(items, s)
}
