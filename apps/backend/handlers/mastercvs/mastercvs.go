// Package mastercvs is POST /v1/resumes/master: a new CV with the whole
// saved profile in a template. It is stored without a file: the client
// draws it (@lazyhundred/cv) and uploads the PDF (PUT /v1/resumes/{id}).
package mastercvs

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/resumes"
)

// Build is the template and the CV's name (the client's words, e.g. the
// template's name in the person's language).
type Build struct {
	TemplateID string `json:"templateId"`
	Label      string `json:"label"`
}

func (f *Build) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.TemplateID, rule.Required, rule.In(resumes.TemplateIDs...)),
		rule.Field(&f.Label, rule.Required, rule.Max(120)),
	)
}

// Store builds the master CV. NOT_FOUND before the profile's first save.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Build]()
	if err != nil {
		return web.Fail(err)
	}
	cv, err := resumes.BuildMaster(r, models.CurrentUser(r).ID, form.TemplateID, form.Label)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv).WithStatus(201)
}
