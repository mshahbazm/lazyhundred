package models

import (
	"time"
	"uuid"
)

// ApplicationEvent is a row of app.application_events.
type ApplicationEvent struct {
	ID            uuid.UUID         `json:"id" db:"id,default"`
	ApplicationID uuid.UUID         `json:"applicationId" db:"application_id"`
	Status        ApplicationStatus `json:"status" db:"status"`
	Note          *string           `json:"note" db:"note"`
	CreatedAt     time.Time         `json:"createdAt" db:"created_at"`

	Application *Application `json:"application,omitzero" model:"belongs_to"`
}

func (ApplicationEvent) TableName() string { return "app.application_events" }
