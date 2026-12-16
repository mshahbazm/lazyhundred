package profile

import (
	"context"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/api"
)

// Saved is the person's profile document as clients see it (the Profile
// contract in packages/shared/src/contracts/profile.ts). The document is
// stored and returned exactly as the client sent it: the clients own its
// shape and migrate it on read.
type Saved struct {
	Data json.RawMessage `json:"data"`
	// Version goes back unchanged with the next save; a save based on an
	// older version is refused (VERSION_CONFLICT).
	Version   int       `json:"version"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type savedRow struct {
	Data      string    `db:"data"`
	Version   int       `db:"version"`
	UpdatedAt time.Time `db:"updated_at"`
}

func (r savedRow) saved() Saved {
	return Saved{Data: json.RawMessage(r.Data), Version: r.Version, UpdatedAt: r.UpdatedAt}
}

// Get is the person's profile; NOT_FOUND before their first save.
func Get(ctx context.Context, userID uuid.UUID) (Saved, error) {
	rows, err := db.Select[savedRow](ctx, "select data::text as data, version, updated_at from app.profiles where user_id = ?", userID)
	if err != nil {
		return Saved{}, err
	}
	if len(rows) == 0 {
		return Saved{}, api.Fail(api.NotFound, "No profile yet")
	}
	return rows[0].saved(), nil
}

// Find is the person's profile, or nil before their first save.
func Find(ctx context.Context, userID uuid.UUID) (*Saved, error) {
	saved, err := Get(ctx, userID)
	if coded, ok := errors.AsType[*api.Error](err); ok && coded.Code == api.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// ForFilling reads the typed profile for deterministic form answers.
// A person who has never saved their profile has no automatic answers.
func ForFilling(ctx context.Context, userID uuid.UUID) (*Profile, error) {
	saved, err := Find(ctx, userID)
	if err != nil || saved == nil {
		return nil, err
	}
	var p Profile
	if err := json.Unmarshal(saved.Data, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Save stores the document and re-derives the summary columns. Saves are
// optimistic: version is the one the client loaded (nil only for the very
// first save), so two devices never silently overwrite each other.
func Save(ctx context.Context, userID uuid.UUID, data json.RawMessage, version *int) (Saved, error) {
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil || doc == nil {
		return Saved{}, api.Invalid("data", "must be a JSON object")
	}
	c := DeriveColumns(doc, date.Now(ctx))
	values := []any{
		c.Headline, c.Country, c.City, c.YearsExperience, c.Skills, c.Categories, c.OpenToWork,
	}

	if version == nil {
		rows, err := db.Select[savedRow](ctx, `
			insert into app.profiles (user_id, data, headline, country, city, years_experience, skills, categories, open_to_work)
			values (?, ?::jsonb, ?, ?, ?, ?, ?, ?, ?)
			on conflict (user_id) do nothing
			returning data::text as data, version, updated_at`,
			append([]any{userID, string(data)}, values...)...)
		if err != nil {
			return Saved{}, err
		}
		if len(rows) == 0 {
			return Saved{}, api.Fail(api.VersionConflict, "A profile already exists: load it, then save")
		}
		return rows[0].saved(), nil
	}

	rows, err := db.Select[savedRow](ctx, `
		update app.profiles set data = ?::jsonb, version = version + 1, headline = ?, country = ?, city = ?,
			years_experience = ?, skills = ?, categories = ?, open_to_work = ?, updated_at = now()
		where user_id = ? and version = ?
		returning data::text as data, version, updated_at`,
		append(append([]any{string(data)}, values...), userID, *version)...)
	if err != nil {
		return Saved{}, err
	}
	if len(rows) == 0 {
		return Saved{}, api.Fail(api.VersionConflict, "Saved elsewhere since you loaded it: reload, then save")
	}
	return rows[0].saved(), nil
}

// Started reports whether the person's profile has content yet: a name, a
// headline, a job or a skill. The document is the client's, so a field of
// another shape counts as empty rather than failing.
func Started(ctx context.Context, userID uuid.UUID) (bool, error) {
	started, err := db.Select[bool](ctx, `select coalesce(
			nullif(data->'identity'->>'firstName', '') is not null
			or nullif(data->>'headline', '') is not null
			or case when jsonb_typeof(data->'work') = 'array' then jsonb_array_length(data->'work') > 0 end
			or case when jsonb_typeof(data->'skills') = 'array' then jsonb_array_length(data->'skills') > 0 end, false)
		from app.profiles where user_id = ?`, userID)
	if err != nil || len(started) == 0 {
		return false, err
	}
	return started[0], nil
}
