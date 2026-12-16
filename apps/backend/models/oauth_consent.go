package models

import (
	"time"
	"uuid"

	"app/pg"
)

// OAuthConsent is a row of app.oauth_consents: a person's Allow for an AI app.
type OAuthConsent struct {
	ID         uuid.UUID  `json:"id" db:"id,default"`
	UserID     uuid.UUID  `json:"userId" db:"user_id"`
	ClientID   uuid.UUID  `json:"clientId" db:"client_id"`
	Scopes     pg.Strings `json:"scopes" db:"scopes"`
	LastUsedAt *time.Time `json:"lastUsedAt" db:"last_used_at"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt  time.Time  `json:"updatedAt" db:"updated_at"`

	User   *User        `json:"user,omitzero" model:"belongs_to"`
	Client *OAuthClient `json:"client,omitzero" model:"belongs_to,foreign_key=client_id"`
}

func (OAuthConsent) TableName() string { return "app.oauth_consents" }
