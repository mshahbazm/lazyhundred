package models

import (
	"time"
	"uuid"
)

// APIToken is a row of app.api_tokens: a bearer token the extension signs in
// with. Only its SHA-256 is stored (package apitokens).
type APIToken struct {
	ID         uuid.UUID  `json:"id" db:"id,default"`
	UserID     uuid.UUID  `json:"userId" db:"user_id"`
	Name       string     `json:"name" db:"name"`
	TokenHash  string     `json:"-" db:"token_hash"`
	LastUsedAt *time.Time `json:"lastUsedAt" db:"last_used_at"`
	ExpiresAt  time.Time  `json:"expiresAt" db:"expires_at"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt  time.Time  `json:"updatedAt" db:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (APIToken) TableName() string { return "app.api_tokens" }
