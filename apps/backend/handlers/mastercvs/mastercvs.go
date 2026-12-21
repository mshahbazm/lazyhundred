// Package mastercvs is POST /v1/resumes/master: a new CV with the whole
// saved profile in a template. It is stored without a file: the client
// draws it (@lazyhundred/cv) and uploads the PDF (PUT /v1/resumes/{id}).
package mastercvs

import (
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/resumes"
)

// Build is the template and the CV's name (the client's words, e.g. the
// template's name in the person's language), and optionally the uploaded CV
// it rebuilds in that template.
type Build struct {
	TemplateID   string `json:"templateId"`
	Label        string `json:"label"`
	FromResumeID string `json:"fromResumeId"`
}

func (f *Build) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TemplateID, rule.Required, rule.In(resumes.TemplateIDs...)),
		rule.Field(&f.Label, rule.Required, rule.Max(120)),
		rule.Field(&f.FromResumeID, rule.UUID),
	)
}

// From is the uploaded CV being rebuilt, if any.
func (f *Build) From() *uuid.UUID {
	if f.FromResumeID == "" {
		return nil
	}
	id := uuid.MustParse(f.FromResumeID)
	return &id
}

// Store builds the master CV. NOT_FOUND before the profile's first save.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Build]()
	if err != nil {
		return web.Fail(err)
	}
	cv, err := resumes.BuildMaster(r, models.CurrentUser(r).ID, form.TemplateID, form.Label, form.From())
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv).WithStatus(201)
}
