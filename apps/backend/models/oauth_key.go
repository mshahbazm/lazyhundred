package models

import (
	"time"
	"uuid"

	"go.laravel.com/crypt"
)

// OAuthKey is a row of app.oauth_keys: an Ed25519 key AI apps' tokens are
// signed with. The id is the key id (kid); PublicKey is its JWK;
// PrivateKey, the private JWK, is stored encrypted under APP_KEY.
type OAuthKey struct {
	ID         uuid.UUID               `json:"id" db:"id,default"`
	PublicKey  string                  `json:"publicKey" db:"public_key"`
	PrivateKey crypt.Encrypted[string] `json:"-" db:"private_key"`
	CreatedAt  time.Time               `json:"createdAt" db:"created_at"`
	UpdatedAt  time.Time               `json:"updatedAt" db:"updated_at"`
}

func (OAuthKey) TableName() string { return "app.oauth_keys" }
