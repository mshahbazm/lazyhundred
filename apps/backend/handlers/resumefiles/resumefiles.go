// Package resumefiles is a CV's file: GET /v1/resumes/{resume}/file (a
// short-lived download link) and PUT /v1/resumes/{resume} (a new file for
// the same CV).
package resumefiles

import (
	"encoding/json"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	resumehandlers "app/handlers/resumes"
	"app/models"
	"app/resumes"
)

// Show answers a download link.
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	link, err := resumes.Download(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(link)
}

// Replacement is multipart/form-data with a new PDF `file`; for a generated
// CV also its content (a JSON string) and design.
type Replacement struct {
	File       *web.Upload                  `json:"file"`
	Text       validation.Sometimes[string] `json:"text"`
	Content    string                       `json:"content"`
	TemplateID string                       `json:"templateId"`
}

func (f *Replacement) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File),
		rule.Field(&f.Text, rule.Max(200_000)),
		rule.Field(&f.Content, rule.JSON),
		rule.Field(&f.TemplateID, rule.In(resumes.TemplateIDs...)),
	)
}

// Replacement reads the file and maps the form (the dashboard's Render too).
func (f Replacement) Replacement() (resumes.Replacement, error) {
	pdf, err := resumehandlers.ReadPDF(f.File)
	if err != nil {
		return resumes.Replacement{}, err
	}
	in := resumes.Replacement{FileName: f.File.Name, PDF: pdf}
	if text, sent := f.Text.Get(); sent {
		in.Text = &text
	}
	if f.Content != "" {
		if err := json.Unmarshal([]byte(f.Content), &in.Content); err != nil {
			return resumes.Replacement{}, api.Invalid("content", "must be a JSON object")
		}
	}
	if f.TemplateID != "" {
		in.TemplateID = &f.TemplateID
	}
	return in, nil
}

// Update replaces the CV's file, keeping its id.
func Update(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Replacement]()
	if err != nil {
		return web.Fail(err)
	}
	in, err := form.Replacement()
	if err != nil {
		return web.Fail(err)
	}
	cv, err := resumes.Replace(r, models.CurrentUser(r).ID, id, in)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv)
}
