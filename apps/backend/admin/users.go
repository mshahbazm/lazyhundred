package admin

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/billing"
	"app/cursor"
	"app/models"
	"app/pg"
	"app/plans"
)

// UserRow is a person in the list.
type UserRow struct {
	ID            uuid.UUID      `db:"id" json:"id"`
	Email         string         `db:"email" json:"email"`
	Name          string         `db:"name" json:"name"`
	Role          models.Role    `db:"role" json:"role"`
	Plan          plans.Plan     `db:"plan" json:"plan"`
	Interval      plans.Interval `db:"-" json:"interval,omitempty"`
	PlanExpiresAt *time.Time     `db:"plan_expires_at" json:"planExpiresAt"`
	HasProfile    bool           `db:"has_profile" json:"hasProfile"`
	SavedJobs     int64          `db:"saved_jobs" json:"savedJobs"`
	Applications  int64          `db:"applications" json:"applications"`
	CVs           int64          `db:"cvs" json:"cvs"`
	ConnectedApps int64          `db:"connected_apps" json:"connectedApps"`
	CreatedAt     time.Time      `db:"created_at" json:"createdAt"`
	LastSeenAt    *time.Time     `db:"last_seen_at" json:"lastSeenAt"`
}

// Resolve stored subscription codes before showing a plan and billing interval.
func (u *UserRow) resolvePlan(now time.Time) {
	active := plans.Dates{Plan: u.Plan, ExpiresAt: u.PlanExpiresAt}.At(now)
	u.Plan, u.Interval = active.Plan, active.Interval
}

// Match the totals on the overview, including open-ended grants.
const activePlan = `(case
 when plan_expires_at <= now() then 'free'
 when plan in ('ultra','ultra_monthly') then 'ultra'
 when plan in ('pro','pass','starter','max','pro_weekly','pro_monthly') then 'pro'
 else 'free' end)`

// Each count is a lookup on the person's own index.
const userRowColumns = `u.id, u.email, u.name, u.role, u.plan, u.plan_expires_at,
  exists (select 1 from app.profiles p where p.user_id = u.id) as has_profile,
  (select count(*) from app.saved_jobs s where s.user_id = u.id and s.status = 'saved') as saved_jobs,
  (select count(*) from app.applications a where a.user_id = u.id) as applications,
  (select count(*) from app.resumes r where r.user_id = u.id) as cvs,
  (select count(*) from app.oauth_consents c where c.user_id = u.id) as connected_apps,
  u.created_at, u.last_seen_at`

// UserFilters are the people list's filters, from the page's address.
type UserFilters struct {
	Q          string `json:"q"`
	Plan       string `json:"plan"` // current access
	Role       string `json:"role"`
	HasProfile *bool  `json:"hasProfile"`
	Cursor     string `json:"cursor"`
}

// Users is a page of people, newest first (users_created_idx).
func Users(ctx context.Context, f UserFilters) (Page[UserRow], error) {
	after := cursor.DecodeOrFirst(&f.Cursor)
	var w pg.Where
	if f.Q != "" {
		w.Add("u.email ilike ? or u.name ilike ?", contains(f.Q), contains(f.Q))
	}
	if plans.IsPlan(f.Plan) {
		w.Add(activePlan+" = ?", f.Plan)
	}
	if f.Role != "" {
		w.Add("u.role = ?", f.Role)
	}
	if f.HasProfile != nil {
		w.Add(map[bool]string{true: "", false: "not "}[*f.HasProfile] + "exists (select 1 from app.profiles p where p.user_id = u.id)")
	}
	if after != nil {
		w.Add("(u.created_at, u.id) < (?, ?)", after.At, after.ID)
	}
	rows, err := db.Select[UserRow](ctx, "select "+userRowColumns+" from app.users u where "+w.SQL()+
		" order by u.created_at desc, u.id desc limit ?", append(w.Args(), pageSize+1)...)
	if err != nil {
		return Page[UserRow]{}, err
	}
	rows, next := cursor.Trim(rows, pageSize, func(r UserRow) cursor.Key { return cursor.Key{At: r.CreatedAt, ID: r.ID} })
	now := date.Now(ctx)
	for i := range rows {
		rows[i].resolvePlan(now)
	}
	return pageOf(f.Cursor, rows, next), nil
}

// User is one person: their account, plan, profile in brief, lists, AI apps
// and what our AI spent on them.
type User struct {
	UserRow
	Image         *string          `json:"image"`
	Locale        *string          `json:"locale"`
	SignIn        []string         `json:"signIn"` // the provider linked: google, linkedin
	Subscribed    bool             `json:"subscribed"`
	PlanStatus    plans.Status     `json:"planStatus"`
	Profile       *ProfileBrief    `json:"profile"`
	CVList        []CV             `json:"cvList"`
	Applications  []Application    `json:"applicationList"`
	SavedJobList  []SavedJob       `json:"savedJobList"`
	Prepared      map[string]int64 `json:"prepared"`
	ConnectedApps []ConnectedApp   `json:"connectedAppList"`
	AI            AISpend          `json:"ai"`
}

type ProfileBrief struct {
	Headline        *string    `db:"headline" json:"headline"`
	Country         *string    `db:"country" json:"country"`
	City            *string    `db:"city" json:"city"`
	YearsExperience *float64   `db:"years_experience" json:"yearsExperience"`
	Skills          int64      `db:"skills" json:"skills"`
	Categories      pg.Strings `db:"categories" json:"categories"`
	OpenToWork      bool       `db:"open_to_work" json:"openToWork"`
	UpdatedAt       time.Time  `db:"updated_at" json:"updatedAt"`
}

type CV struct {
	ID        uuid.UUID `db:"id" json:"id"`
	Label     string    `db:"label" json:"label"`
	Source    string    `db:"source" json:"source"`
	Status    *string   `db:"status" json:"status"`
	IsDefault bool      `db:"is_default" json:"isDefault"`
	SizeBytes *int32    `db:"size_bytes" json:"sizeBytes"`
	CreatedAt time.Time `db:"created_at" json:"createdAt"`
}

type Application struct {
	ID        uuid.UUID  `db:"id" json:"id"`
	JobID     *uuid.UUID `db:"job_id" json:"jobId"`
	Title     *string    `db:"title" json:"title"`
	Company   *string    `db:"company" json:"company"`
	Status    string     `db:"status" json:"status"`
	Source    string     `db:"source" json:"source"`
	AppliedAt *time.Time `db:"applied_at" json:"appliedAt"`
	UpdatedAt time.Time  `db:"updated_at" json:"updatedAt"`
}

type SavedJob struct {
	ID        uuid.UUID  `db:"id" json:"id"`
	JobID     *uuid.UUID `db:"job_id" json:"jobId"`
	Title     *string    `db:"title" json:"title"`
	Company   *string    `db:"company" json:"company"`
	Status    string     `db:"status" json:"status"`
	CreatedAt time.Time  `db:"created_at" json:"createdAt"`
}

type ConnectedApp struct {
	ClientID    string     `db:"client_id" json:"clientId"`
	Name        *string    `db:"name" json:"name"`
	URI         *string    `db:"uri" json:"uri"`
	Icon        *string    `db:"icon" json:"icon"`
	ConnectedAt time.Time  `db:"connected_at" json:"connectedAt"`
	LastUsedAt  *time.Time `db:"last_used_at" json:"lastUsedAt"`
}

type AISpend struct {
	Calls30d        int64    `db:"calls_30d" json:"calls30d"`
	CostMicroUSD30d int64    `db:"cost_30d" json:"costMicroUsd30d"`
	CostMicroUSDAll int64    `db:"cost_all" json:"costMicroUsdAll"`
	Recent          []AICall `db:"-" json:"recent"`
}

type AICall struct {
	ID           uuid.UUID `db:"id" json:"id"`
	Purpose      string    `db:"purpose" json:"purpose"`
	Model        string    `db:"model" json:"model"`
	Outcome      string    `db:"outcome" json:"outcome"`
	InputTokens  int32     `db:"input_tokens" json:"inputTokens"`
	OutputTokens int32     `db:"output_tokens" json:"outputTokens"`
	CostMicroUSD *int32    `db:"cost_micro_usd" json:"costMicroUsd"`
	CreatedAt    time.Time `db:"created_at" json:"createdAt"`
}

// userList is how many of each of a person's lists the page shows (newest first).
const userList = 50

// FindUser is one person in full.
func FindUser(ctx context.Context, id uuid.UUID) (User, error) {
	row, err := db.SelectOne[UserRow](ctx, "select "+userRowColumns+" from app.users u where u.id = ?", id)
	if err != nil {
		return User{}, err
	}
	account, err := db.SelectOne[models.User](ctx, "select * from app.users where id = ?", id)
	if err != nil {
		return User{}, err
	}
	now := date.Now(ctx)
	row.resolvePlan(now)
	u := User{UserRow: row, Image: account.Image, Locale: account.Locale, PlanStatus: account.PlanDates().Status(now)}

	u.SignIn = []string{}
	if account.Provider != nil {
		u.SignIn = append(u.SignIn, string(*account.Provider))
	}
	if u.Subscribed, err = billing.HasSubscription(ctx, id); err != nil {
		return User{}, err
	}
	profiles, err := db.Select[ProfileBrief](ctx, `
		select headline, country, city, years_experience::float8, cardinality(skills)::bigint as skills,
		  categories, open_to_work, updated_at
		from app.profiles where user_id = ?`, id)
	if err != nil {
		return User{}, err
	}
	if len(profiles) > 0 {
		u.Profile = &profiles[0]
	}
	if u.CVList, err = db.Select[CV](ctx, `
		select id, label, source, status, is_default, size_bytes, created_at
		from app.resumes where user_id = ? order by created_at desc`, id); err != nil {
		return User{}, err
	}
	if u.Applications, err = db.Select[Application](ctx, `
		select id, job_id, title, company, status, source, applied_at, updated_at
		from app.applications where user_id = ? order by updated_at desc limit ?`, id, userList); err != nil {
		return User{}, err
	}
	if u.SavedJobList, err = db.Select[SavedJob](ctx, `
		select id, job_id, title, company, status, created_at
		from app.saved_jobs where user_id = ? order by created_at desc limit ?`, id, userList); err != nil {
		return User{}, err
	}
	type statusCount struct {
		Status string `db:"status"`
		N      int64  `db:"n"`
	}
	prepared, err := db.Select[statusCount](ctx,
		"select status, count(*) as n from app.prepared_applications where user_id = ? group by status", id)
	if err != nil {
		return User{}, err
	}
	u.Prepared = map[string]int64{}
	for _, p := range prepared {
		u.Prepared[p.Status] = p.N
	}
	if u.ConnectedApps, err = db.Select[ConnectedApp](ctx, `
		select c.client_id::text as client_id, nullif(btrim(o.name), '') as name, o.uri, o.logo_uri as icon,
		  c.updated_at as connected_at, c.last_used_at
		from app.oauth_consents c join app.oauth_clients o on o.id = c.client_id
		where c.user_id = ? order by c.created_at desc`, id); err != nil {
		return User{}, err
	}
	if u.AI, err = db.SelectOne[AISpend](ctx, `
		select count(*) filter (where created_at >= now() - interval '30 days') as calls_30d,
		  coalesce(sum(cost_micro_usd) filter (where created_at >= now() - interval '30 days'), 0)::bigint as cost_30d,
		  coalesce(sum(cost_micro_usd), 0)::bigint as cost_all
		from app.ai_calls where user_id = ?`, id); err != nil {
		return User{}, err
	}
	if u.AI.Recent, err = db.Select[AICall](ctx, `
		select id, purpose, model, outcome, input_tokens, output_tokens,
		  case when input_tokens = 0 and output_tokens = 0 then nullif(cost_micro_usd, 0)
		       else cost_micro_usd end as cost_micro_usd, created_at
		from app.ai_calls where user_id = ? order by created_at desc limit 20`, id); err != nil {
		return User{}, err
	}
	return u, nil
}

// Plans are the plans staff can set, cheapest first.
var Plans = plans.IDs
