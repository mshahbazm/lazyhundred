// Package profilepages is the person's public profile page: their settings
// (owner routes) and the published view anyone can read. A page shows the
// saved profile document through PublicProfile; there is no second copy.
package profilepages

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/api"
	"app/models"
)

// Sections are the parts of the profile that stay hidden on the public page
// until the owner turns them on in Show.
var Sections = []string{"email", "phone", "photo", "personal", "links", "salary", "workAuthorization", "coverLetter"}

// Reserved are addresses we keep for ourselves: they would clash with site
// paths or look official.
var Reserved = []string{
	"about", "account", "admin", "api", "app", "assets", "auth", "blog", "careers", "contact",
	"dashboard", "docs", "edit", "email", "help", "home", "jobs", "legal", "login", "logout",
	"mail", "mcp", "new", "null", "page", "pages", "pricing", "privacy", "profile", "register",
	"root", "search", "security", "settings", "shortlisted", "lazyhundred", "signin", "signup", "static",
	"status", "support", "team", "terms", "undefined", "www",
}

// HandleShape is a handle's form: lower-case letters, digits and single
// hyphens (3 to 40 long; the database checks the same).
var HandleShape = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// IsReserved reports whether a handle is one of ours.
func IsReserved(handle string) bool { return slices.Contains(Reserved, handle) }

// Page is the owner's view of their page settings (contracts/profile-pages.ts).
type Page struct {
	Handle    string          `json:"handle"`
	Published bool            `json:"published"`
	Show      map[string]bool `json:"show"`
	Template  *string         `json:"template"`
	// PublishedAt is when it was first published; nil if never.
	PublishedAt *time.Time `json:"publishedAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

func from(r models.ProfilePage) Page {
	show := r.Show.V
	if show == nil {
		show = map[string]bool{}
	}
	return Page{
		Handle: r.Handle, Published: r.Published, Show: show, Template: r.Template,
		PublishedAt: r.PublishedAt, UpdatedAt: r.UpdatedAt,
	}
}

// Get is the person's page settings; NOT_FOUND before they made one.
func Get(ctx context.Context, userID uuid.UUID) (Page, error) {
	rows, err := db.Select[models.ProfilePage](ctx, "select * from app.profile_pages where user_id = ?", userID)
	if err != nil {
		return Page{}, err
	}
	if len(rows) == 0 {
		return Page{}, api.Fail(api.NotFound, "No profile page yet")
	}
	return from(rows[0]), nil
}

// Settings are what a save changes; nil fields keep their value (Show
// replaces the whole map when sent; SetTemplate with a nil Template clears it).
type Settings struct {
	Handle      string
	Published   *bool
	Show        map[string]bool
	Template    *string
	SetTemplate bool
}

// Save creates or updates the page in one statement. Publishing needs a
// saved profile; publishedAt is set the first time only; a handle someone
// else has is HANDLE_TAKEN.
func Save(ctx context.Context, userID uuid.UUID, s Settings) (Page, error) {
	if s.Published != nil && *s.Published {
		has, err := db.SelectOne[bool](ctx, "select exists (select 1 from app.profiles where user_id = ?)", userID)
		if err != nil {
			return Page{}, err
		}
		if !has {
			return Page{}, api.Invalid("published", "Save a profile before publishing the page")
		}
	}
	var show *string
	if s.Show != nil {
		raw, err := json.Marshal(s.Show)
		if err != nil {
			return Page{}, err
		}
		text := string(raw)
		show = &text
	}
	published := s.Published != nil && *s.Published
	rows, err := db.Select[models.ProfilePage](ctx, `
		insert into app.profile_pages as p (user_id, handle, published, show, template, published_at)
		values (?, ?, ?, coalesce(?::jsonb, '{}'::jsonb), ?, case when ?::boolean then now() end)
		on conflict (user_id) do update set
			handle = excluded.handle,
			published = case when ?::boolean then excluded.published else p.published end,
			published_at = case when ?::boolean then coalesce(p.published_at, now()) else p.published_at end,
			show = coalesce(?::jsonb, p.show),
			template = case when ?::boolean then excluded.template else p.template end,
			updated_at = now()
		returning *`,
		userID, s.Handle, published, show, s.Template, published,
		s.Published != nil, published, show, s.SetTemplate)
	if db.IsUniqueViolation(err) {
		// The only other unique key is the handle: someone else has it.
		return Page{}, api.Fail(api.HandleTaken, "That handle belongs to someone else")
	}
	if err != nil {
		return Page{}, err
	}
	return from(rows[0]), nil
}

// Public is a published page as anyone sees it (contracts/profile-pages.ts PublicPage).
type Public struct {
	Handle    string         `json:"handle"`
	Template  *string        `json:"template"`
	Profile   map[string]any `json:"profile"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// FindPublic is the published page at handle. Unpublished and unknown handles are both NOT_FOUND (don't
// reveal which).
func FindPublic(ctx context.Context, handle string) (Public, error) {
	type row struct {
		Handle    string                   `db:"handle"`
		Template  *string                  `db:"template"`
		Show      db.JSON[map[string]bool] `db:"show"`
		Data      db.JSON[map[string]any]  `db:"data"`
		UpdatedAt time.Time                `db:"updated_at"`
	}
	rows, err := db.Select[row](ctx, `
		select pp.handle, pp.template, pp.show, p.data, p.updated_at
		from app.profile_pages pp
		join app.profiles p on p.user_id = pp.user_id
		where pp.handle = ? and pp.published`, handle)
	if err != nil {
		return Public{}, err
	}
	if len(rows) == 0 {
		return Public{}, api.Fail(api.NotFound, "No such page")
	}
	r := rows[0]
	return Public{Handle: r.Handle, Template: r.Template, Profile: PublicProfile(r.Data.V, r.Show.V), UpdatedAt: r.UpdatedAt}, nil
}

// What a published page shows a stranger: an allowlist, so a field added to
// the profile later stays private until it is listed here.
var (
	// publicParts describe the person's work: public once the page is published.
	publicParts = []string{
		"headline", "summary", "highlights", "industries", "aboutCandidate",
		"skills", "work", "education", "languages", "certifications",
	}
	identityAlways    = []string{"firstName", "lastName", "location", "city", "country", "pronouns"}
	identityBySection = map[string][]string{
		"email":    {"email"},
		"phone":    {"phone"},
		"photo":    {"photo"},
		"personal": {"dateOfBirth", "nationality", "sex", "drivingLicence"},
	}
	factsAlways    = []string{"jobType", "timezone", "englishLevel", "yearsOfExperience", "noticeDays", "openToWork"}
	factsBySection = map[string][]string{
		"salary":            {"salaryHourly", "salaryMonthly", "salaryCurrency"},
		"workAuthorization": {"needsSponsorship", "authorizedCountries", "relocation", "hoursOverlap"},
	}
)

// PublicProfile is the profile document as a stranger may see it. Never
// public, whatever show says: sources (the raw text the profile was made
// from), onboarding state, europass extras.
func PublicProfile(profile map[string]any, show map[string]bool) map[string]any {
	out := map[string]any{}
	for _, k := range publicParts {
		if v, ok := profile[k]; ok {
			out[k] = v
		}
	}
	out["identity"] = pick(profile["identity"], identityAlways, identityBySection, show)
	out["facts"] = pick(profile["facts"], factsAlways, factsBySection, show)
	if links, ok := profile["links"].(map[string]any); ok && show["links"] {
		out["links"] = links
	}
	if letter, ok := profile["coverLetter"]; ok && show["coverLetter"] {
		out["coverLetter"] = letter
	}
	return out
}

func pick(source any, always []string, bySection map[string][]string, show map[string]bool) map[string]any {
	out := map[string]any{}
	m, ok := source.(map[string]any)
	if !ok {
		return out
	}
	keys := slices.Clone(always)
	for section, extra := range bySection {
		if show[section] {
			keys = append(keys, extra...)
		}
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	return out
}
