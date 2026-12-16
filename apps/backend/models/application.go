package models

import (
	"time"
	"uuid"

	"go.laravel.com/db"
)

// ApplicationStatus is where an application stands, as the person tracks it.
type ApplicationStatus string

const (
	Draft        ApplicationStatus = "draft"
	Applied      ApplicationStatus = "applied"
	Interviewing ApplicationStatus = "interviewing"
	Offer        ApplicationStatus = "offer"
	Hired        ApplicationStatus = "hired"
	Rejected     ApplicationStatus = "rejected"
	Withdrawn    ApplicationStatus = "withdrawn"
)

// QuestionAnswer is one question the form asked and what was answered.
type QuestionAnswer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Application is a row of app.applications.
type Application struct {
	ID              uuid.UUID                 `json:"id" db:"id,default"`
	UserID          uuid.UUID                 `json:"userId" db:"user_id"`
	JobID           *uuid.UUID                `json:"jobId" db:"job_id"`
	URL             string                    `json:"url" db:"url"`
	URLKey          string                    `json:"urlKey" db:"url_key"`
	Title           *string                   `json:"title" db:"title"`
	Company         *string                   `json:"company" db:"company"`
	ATS             *string                   `json:"ats" db:"ats"`
	Status          ApplicationStatus         `json:"status" db:"status,default"`
	Source          string                    `json:"source" db:"source"`
	ResumeID        *uuid.UUID                `json:"resumeId" db:"resume_id"`
	CoverLetter     *string                   `json:"coverLetter" db:"cover_letter"`
	Answers         db.JSON[[]QuestionAnswer] `json:"answers" db:"answers,default"`
	Notes           *string                   `json:"notes" db:"notes"`
	AppliedAt       *time.Time                `json:"appliedAt" db:"applied_at"`
	StatusChangedAt time.Time                 `json:"statusChangedAt" db:"status_changed_at,default"`
	CreatedAt       time.Time                 `json:"createdAt" db:"created_at"`
	UpdatedAt       time.Time                 `json:"updatedAt" db:"updated_at"`
	JobKey          string                    `json:"jobKey" db:"job_key"`

	User   *User              `json:"user,omitzero" model:"belongs_to"`
	Job    *Job               `json:"job,omitzero" model:"belongs_to"`
	Resume *Resume            `json:"resume,omitzero" model:"belongs_to"`
	Events []ApplicationEvent `json:"events,omitzero" model:"has_many"`
}

func (Application) TableName() string { return "app.applications" }
