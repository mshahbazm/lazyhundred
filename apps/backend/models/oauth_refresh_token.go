package models

import (
	"time"
	"uuid"

	"app/pg"
)

// OAuthRefreshToken is a row of app.oauth_refresh_tokens (the token's hash).
type OAuthRefreshToken struct {
	ID        uuid.UUID  `json:"id" db:"id,default"`
	UserID    uuid.UUID  `json:"userId" db:"user_id"`
	ClientID  uuid.UUID  `json:"clientId" db:"client_id"`
	TokenHash string     `json:"-" db:"token_hash"`
	Scopes    pg.Strings `json:"scopes" db:"scopes"`
	AuthTime  time.Time  `json:"authTime" db:"auth_time"`
	ExpiresAt time.Time  `json:"expiresAt" db:"expires_at"`
	RevokedAt *time.Time `json:"revokedAt" db:"revoked_at"`
	RotatedAt *time.Time `json:"rotatedAt" db:"rotated_at"`
	CreatedAt time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time  `json:"updatedAt" db:"updated_at"`

	User   *User        `json:"user,omitzero" model:"belongs_to"`
	Client *OAuthClient `json:"client,omitzero" model:"belongs_to,foreign_key=client_id"`
}

func (OAuthRefreshToken) TableName() string { return "app.oauth_refresh_tokens" }
