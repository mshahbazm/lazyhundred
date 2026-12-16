// Package tailoredcvs is POST /v1/resumes/tailored: a CV version for one
// job, written by our AI from the person's real profile. It answers the CV
// at once with status "writing"; GET /v1/resumes/{id} says when it is
// written (status null, content set, no file yet: the client draws and
// uploads it) or failed. AI_UNAVAILABLE when this server has no AI. Capped
// per day by plan (routes/api.go). The MCP's tailor_cv calls it too.
package tailoredcvs

import (
	"strings"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/resumes"
)

// Request names the job (one of jobId, a job in the directory, or jobText, a
// posting's words), the person's note and the template.
type Request struct {
	JobID      string `json:"jobId"`
	JobText    string `json:"jobText"`
	Note       string `json:"note"`
	TemplateID string `json:"templateId"`
}

func (f *Request) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.JobID, rule.UUID),
		rule.Field(&f.JobText, rule.Min(80), rule.Max(60_000)),
		rule.Field(&f.Note, rule.Max(2_000)),
		rule.Field(&f.TemplateID, rule.In(resumes.TemplateIDs...)),
	)
}

// Tailoring maps the form to the request (the default template when none
// is named); a request naming neither a job nor its text is VALIDATION_FAILED.
func (f Request) Tailoring() (resumes.TailorRequest, error) {
	if f.JobID == "" && strings.TrimSpace(f.JobText) == "" {
		return resumes.TailorRequest{}, api.Invalid("jobId", "Name a job (jobId) or give its text (jobText)")
	}
	in := resumes.TailorRequest{JobText: f.JobText, Note: f.Note, TemplateID: f.TemplateID}
	if f.JobID != "" {
		id := uuid.MustParse(f.JobID)
		in.JobID, in.JobText = &id, ""
	}
	if in.TemplateID == "" {
		in.TemplateID = resumes.DefaultTemplate
	}
	return in, nil
}

// Store starts the tailoring and answers the CV being written.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Request]()
	if err != nil {
		return web.Fail(err)
	}
	in, err := form.Tailoring()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if resumes.TailoringCap.LimitFor(r, user) == 0 {
		return web.Fail(api.Fail(api.Forbidden, "Tailored CVs require Pro"))
	}
	cv, err := resumes.StartTailoring(r, user.ID, in)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv).WithStatus(202)
}
