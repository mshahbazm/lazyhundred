package models

import (
	"time"

	"go.laravel.com/date"
)

// MonthBuild is a row of crawl.month_builds.
type MonthBuild struct {
	ID        date.Date `json:"month" db:"month"`
	Employers int32     `json:"employers" db:"employers"`
	BuiltAt   time.Time `json:"builtAt" db:"built_at,default"`
}

func (MonthBuild) TableName() string { return "crawl.month_builds" }
