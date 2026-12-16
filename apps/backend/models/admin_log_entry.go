package models

import (
	"time"
	"uuid"
)

// AdminLogEntry is a row of app.admin_log_entries.
type AdminLogEntry struct {
	ID          uuid.UUID  `json:"id" db:"id,default"`
	ActorID     *uuid.UUID `json:"actorId" db:"actor_id"`
	Action      string     `json:"action" db:"action"`
	TargetKind  string     `json:"targetKind" db:"target_kind"`
	TargetID    uuid.UUID  `json:"targetId" db:"target_id"`
	TargetLabel string     `json:"targetLabel" db:"target_label"`
	Before      *string    `json:"before" db:"before"`
	After       *string    `json:"after" db:"after"`
	CreatedAt   time.Time  `json:"createdAt" db:"created_at"`

	Actor *User `json:"actor,omitzero" model:"belongs_to,foreign_key=actor_id"`
}

func (AdminLogEntry) TableName() string { return "app.admin_log_entries" }
