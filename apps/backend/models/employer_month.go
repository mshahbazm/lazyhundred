package models

import (
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/company"
)

// EmployerMonth has a composite key (employer_id, month), so it is no model:
// read and write it with db.Table or SQL.
//
// EmployerMonth is a row of app.employer_months.
type EmployerMonth struct {
	EmployerID     uuid.UUID                       `json:"employerId" db:"employer_id"`
	Month          date.Date                       `json:"month" db:"month"`
	Opened         int32                           `json:"opened" db:"opened"`
	Backlog        int32                           `json:"backlog" db:"backlog"`
	Closed         int32                           `json:"closed" db:"closed"`
	OpenAtEnd      int32                           `json:"openAtEnd" db:"open_at_end"`
	MedianDaysOpen *float64                        `json:"medianDaysOpen" db:"median_days_open"`
	DaysOpenJobs   int32                           `json:"daysOpenJobs" db:"days_open_jobs"`
	OpenedBy       db.JSON[company.MonthBreakdown] `json:"openedBy" db:"opened_by"`
	OpenBy         db.JSON[company.MonthBreakdown] `json:"openBy" db:"open_by"`
	BuiltAt        time.Time                       `json:"builtAt" db:"built_at,default"`
}

func (EmployerMonth) TableName() string { return "app.employer_months" }
