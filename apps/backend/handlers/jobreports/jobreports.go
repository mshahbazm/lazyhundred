// Package jobreports is POST /v1/jobs/{id}/report: a person flags a job
// (scam, filled, broken link…). Reporting again replaces the earlier report.
package jobreports

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/directory"
	"app/models"
)

// ReportForm is why, and an optional note.
type ReportForm struct {
	Reason string  `json:"reason"`
	Note   *string `json:"note"`
}

func (f *ReportForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Reason, rule.Required, rule.In(directory.ReportReasons...)),
		rule.Field(&f.Note, rule.Max(1000)),
	)
}

// Store records the report.
func Store(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[ReportForm]()
	if err != nil {
		return web.Fail(err)
	}
	report, err := directory.ReportJob(r, models.CurrentUser(r).ID, id, form.Reason, form.Note)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(report)
}
