package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/apply"
)

// PreparedApplication is a row of app.prepared_applications.
type PreparedApplication struct {
	ID            uuid.UUID                 `json:"id" db:"id,default"`
	UserID        uuid.UUID                 `json:"userId" db:"user_id"`
	JobID         uuid.UUID                 `json:"jobId" db:"job_id"`
	EmployerID    *uuid.UUID                `json:"employerId" db:"employer_id"`
	URL           string                    `json:"url" db:"url"`
	ATS           *string                   `json:"ats" db:"ats"`
	Title         *string                   `json:"title" db:"title"`
	Company       *string                   `json:"company" db:"company"`
	Status        apply.Status              `json:"status" db:"status,default"`
	Reason        *string                   `json:"reason" db:"reason"`
	FormSource    apply.FormSource          `json:"formSource" db:"form_source,default"`
	Questions     db.JSON[[]apply.Question] `json:"questions" db:"questions,default"`
	Answers       db.JSON[[]apply.Answer]   `json:"answers" db:"answers,default"`
	Gaps          int16                     `json:"gaps" db:"gaps,default"`
	ResumeID      *uuid.UUID                `json:"resumeId" db:"resume_id"`
	CoverLetter   *string                   `json:"coverLetter" db:"cover_letter"`
	PreparedBy    *string                   `json:"preparedBy" db:"prepared_by"`
	ApplicationID *uuid.UUID                `json:"applicationId" db:"application_id"`
	FormReadAt    *time.Time                `json:"formReadAt" db:"form_read_at"`
	AIAskedAt     *time.Time                `json:"aiAskedAt" db:"ai_asked_at"`
	QueuedAt      *time.Time                `json:"queuedAt" db:"queued_at"`
	StartedAt     *time.Time                `json:"startedAt" db:"started_at"`
	FinishedAt    *time.Time                `json:"finishedAt" db:"finished_at"`
	CreatedAt     time.Time                 `json:"createdAt" db:"created_at"`
	UpdatedAt     time.Time                 `json:"updatedAt" db:"updated_at"`

	User        *User        `json:"user,omitzero" model:"belongs_to"`
	Job         *Job         `json:"job,omitzero" model:"belongs_to"`
	Employer    *Employer    `json:"employer,omitzero" model:"belongs_to"`
	Resume      *Resume      `json:"resume,omitzero" model:"belongs_to"`
	Application *Application `json:"application,omitzero" model:"belongs_to"`
}

func (PreparedApplication) TableName() string { return "app.prepared_applications" }
