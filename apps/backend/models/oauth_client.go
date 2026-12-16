package models

import (
	"time"
	"uuid"

	"app/pg"
)

// OAuthClient is a row of app.oauth_clients: an AI app that registered. Its
// id is the client_id it sends.
type OAuthClient struct {
	ID           uuid.UUID  `json:"id" db:"id,default"`
	Name         *string    `json:"name" db:"name"`
	URI          *string    `json:"uri" db:"uri"`
	LogoURI      *string    `json:"logoUri" db:"logo_uri"`
	SecretHash   *string    `json:"-" db:"secret_hash"`
	AuthMethod   string     `json:"authMethod" db:"auth_method"`
	RedirectURIs pg.Strings `json:"redirectUris" db:"redirect_uris"`
	GrantTypes   pg.Strings `json:"grantTypes" db:"grant_types"`
	Scopes       pg.Strings `json:"scopes" db:"scopes"`
	AllowedAt    *time.Time `json:"allowedAt" db:"allowed_at"`
	CreatedAt    time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt    time.Time  `json:"updatedAt" db:"updated_at"`
}

func (OAuthClient) TableName() string { return "app.oauth_clients" }
