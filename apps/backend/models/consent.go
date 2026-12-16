package models

import (
	"time"
	"uuid"
)

// Consent is a row of app.consents.
type Consent struct {
	ID             uuid.UUID  `json:"id" db:"id,default"`
	UserID         uuid.UUID  `json:"userId" db:"user_id"`
	Scope          string     `json:"scope" db:"scope"`
	WordingVersion string     `json:"wordingVersion" db:"wording_version"`
	WithdrawnAt    *time.Time `json:"withdrawnAt" db:"withdrawn_at"`
	// CreatedAt is when it was granted.
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`

	User *User `json:"user,omitzero" model:"belongs_to"`
}

func (Consent) TableName() string { return "app.consents" }
