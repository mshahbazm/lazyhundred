package models

import (
	"time"
	"uuid"
)

// DataKey is a row of app.data_keys.
type DataKey struct {
	ID         uuid.UUID  `json:"id" db:"id,default"`
	Name       string     `json:"name" db:"name"`
	KeyHash    string     `json:"-" db:"key_hash"`
	KeyPrefix  string     `json:"keyPrefix" db:"key_prefix"`
	CreatedAt  time.Time  `json:"createdAt" db:"created_at"`
	RevokedAt  *time.Time `json:"revokedAt" db:"revoked_at"`
	LastUsedAt *time.Time `json:"lastUsedAt" db:"last_used_at"`
}

func (DataKey) TableName() string { return "app.data_keys" }
