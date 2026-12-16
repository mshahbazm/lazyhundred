package models

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/auth"
	"go.laravel.com/auth/social"
	"go.laravel.com/db"

	"app/plans"
)

// Role says what a person may open beyond their own account: admins open
// the admin area. Set by `admin:grant` or another admin, never by a client.
type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

// User is a row of app.users. Nobody has a password: a person signs in with
// Google or LinkedIn (Provider/ProviderID link that account), so every
// address on an account is proven.
type User struct {
	ID            uuid.UUID               `json:"id" db:"id,default"`
	Name          string                  `json:"name" db:"name"`
	Email         string                  `json:"email" db:"email"`
	Image         *string                 `json:"image" db:"image"`
	Provider      *social.Provider        `json:"provider" db:"provider"`
	ProviderID    *string                 `json:"-" db:"provider_id"`
	Plan          plans.Plan              `json:"plan" db:"plan,default"`
	Locale        *string                 `json:"locale" db:"locale"`
	Settings      db.JSON[map[string]any] `json:"settings" db:"settings,default"`
	LastSeenAt    *time.Time              `json:"lastSeenAt" db:"last_seen_at"`
	CreatedAt     time.Time               `json:"createdAt" db:"created_at"`
	UpdatedAt     time.Time               `json:"updatedAt" db:"updated_at"`
	PlanStartedAt time.Time               `json:"planStartedAt" db:"plan_started_at,default"`
	PlanExpiresAt *time.Time              `json:"planExpiresAt" db:"plan_expires_at"`
	Role          Role                    `json:"role" db:"role,default"`

	Profile              *Profile              `json:"profile,omitzero" model:"has_one,foreign_key=user_id"`
	ProfilePage          *ProfilePage          `json:"profilePage,omitzero" model:"has_one,foreign_key=user_id"`
	Resumes              []Resume              `json:"resumes,omitzero" model:"has_many"`
	Answers              []Answer              `json:"answers,omitzero" model:"has_many"`
	Applications         []Application         `json:"applications,omitzero" model:"has_many"`
	SavedJobs            []SavedJob            `json:"savedJobs,omitzero" model:"has_many"`
	PendingQuestions     []PendingQuestion     `json:"pendingQuestions,omitzero" model:"has_many"`
	PreparedApplications []PreparedApplication `json:"preparedApplications,omitzero" model:"has_many"`
	Consents             []Consent             `json:"consents,omitzero" model:"has_many"`
}

func (User) TableName() string { return "app.users" }

// IsAdmin reports whether the person opens the admin area.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// PlanDates are the user's plan columns, for the rules in package plans.
func (u User) PlanDates() plans.Dates {
	return plans.Dates{Plan: u.Plan, StartedAt: u.PlanStartedAt, ExpiresAt: u.PlanExpiresAt}
}

// AuthIdentifier is the id the session keeps for the signed-in user.
func (u User) AuthIdentifier() string { return u.ID.String() }

// AuthPassword is empty: nobody signs in with a password (Google or LinkedIn).
func (User) AuthPassword() string { return "" }

// AuthRememberToken is empty: sessions last SESSION_LIFETIME, there is no
// "remember me" cookie.
func (User) AuthRememberToken() string { return "" }

// CurrentUser is the signed-in user, from the session (dashboard) or a
// bearer token (extension); nil for a guest.
func CurrentUser(ctx context.Context) *User {
	return auth.User[User](ctx)
}
