// Package cvs is the dashboard's CVs page (/app/cvs): upload a PDF, build a
// CV from the profile, tailor one for a job (our AI), pick its design, edit
// what it shows, download, rename, make one the default, delete. The page
// draws generated CVs with the shared templates (@lazyhundred/cv) and
// uploads the PDF (Render); the content is ours (resumes/build.go, tailor.go).
package cvs

import (
	"errors"
	"uuid"

	"go.laravel.com/config"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/handlers/mastercvs"
	"app/handlers/resumefiles"
	resumeapi "app/handlers/resumes"
	signinpage "app/handlers/signin"
	"app/handlers/tailoredcvs"
	"app/models"
	"app/previews"
	"app/profile"
	"app/resources"
	"app/resumes"
)

// Index opens the builder introduction until the person has a CV.
func Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user == nil {
		return builder(r, "home")
	}
	if id, err := uuid.Parse(r.URL.Query().Get("tailor")); err == nil {
		return web.Redirect("/app/cvs/new?tailor=" + id.String())
	}
	list, err := resumes.List(r, user.ID, true)
	if err != nil {
		return web.Fail(err)
	}
	if len(list) == 0 {
		return builder(r, "home")
	}
	head.Merge(r, head.Head{Robots: "noindex"})
	contents, err := resumes.Contents(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	saved, err := profile.Find(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"resumes": list, "contents": contents, "profile": nil}
	if saved != nil {
		props["profile"] = saved.Data
	}
	return inertia.Render("Cvs", props)
}

func New(format string) web.Handler {
	return func(r *web.Request) *web.Response {
		return builder(r, format)
	}
}

func builder(r *web.Request, format string) *web.Response {
	page := resources.CVPages[format]
	meta := previews.Page("cv-"+format, config.From(r).App.URL+r.URL.Path)
	meta.Canonical = head.CurrentURL()
	user := models.CurrentUser(r)
	if user != nil || r.URL.RawQuery != "" {
		meta.Robots = "noindex"
	}
	head.Merge(r, meta)
	if user == nil {
		inertia.ViewData(r, "cvPage", page)
		inertia.ViewData(r, "cvPages", resources.CVPages)
		props := signinpage.FormProps(r)
		props["format"] = format
		return inertia.Render("CvBuilder", props)
	}
	saved, err := profile.Find(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	props := inertia.Props{"format": format, "profile": saved, "tailorJob": nil}
	if format != "home" {
		upload, err := resumes.Latest(r, user.ID)
		if err != nil {
			return web.Fail(err)
		}
		props["upload"] = upload
	}
	if id, err := uuid.Parse(r.URL.Query().Get("tailor")); err == nil {
		if job, err := resumes.PostingOf(r, id); err == nil {
			props["tailorJob"] = map[string]any{"id": id, "title": job.Title, "company": job.Company}
		}
	}
	return inertia.Render("CvBuilder", props)
}

func Design(r *web.Request) *web.Response {
	return existing(r, "CvBuilder")
}

func EditContents(r *web.Request) *web.Response {
	return existing(r, "CvEdit")
}

func existing(r *web.Request, component string) *web.Response {
	id, err := api.ID(r, "resume")
	if err != nil {
		return web.Abort(404)
	}
	user := models.CurrentUser(r)
	cv, err := resumes.Get(r, user.ID, id)
	if coded, ok := errors.AsType[*api.Error](err); ok && coded.Code == api.NotFound {
		return web.Abort(404)
	}
	if err != nil {
		return web.Fail(err)
	}
	if cv.Source != "generated" || cv.Status != nil || cv.Content == nil {
		return web.Abort(404)
	}
	saved, err := profile.Find(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	if saved == nil {
		return web.RedirectRoute("cvs")
	}
	return inertia.Render(component, inertia.Props{"resume": cv.Resume, "content": cv.Content, "profile": saved})
}

// Build makes a CV from the saved profile in a template and opens it in the
// editor, which draws it and uploads the PDF.
func Build(r *web.Request) *web.Response {
	form, err := r.Validate[mastercvs.Build]()
	if err != nil {
		return web.Fail(err)
	}
	made, err := resumes.BuildMaster(r, models.CurrentUser(r).ID, form.TemplateID, form.Label, form.From())
	if err != nil {
		return api.FormFailure(err, "templateId")
	}
	return web.Redirect("/app/cvs/" + made.ID.String() + "/edit")
}

// Tailor starts a CV for one job (our AI, queued); the page asks again
// until it is written, then draws it. Capped with the API's tailoring.
func Tailor(r *web.Request) *web.Response {
	form, err := r.Validate[tailoredcvs.Request]()
	if err != nil {
		return web.Fail(err)
	}
	in, err := form.Tailoring()
	if err == nil {
		_, err = resumes.StartTailoring(r, models.CurrentUser(r).ID, in)
	}
	if err != nil {
		return api.FormFailure(err, "job")
	}
	return web.RedirectRoute("cvs")
}

// Render stores the PDF the page drew for a generated CV, with the content
// and design it drew (the list drawing a new CV, a new design, an edit), and
// leaves the person where they were.
func Render(r *web.Request) *web.Response {
	id, err := api.ID(r, "resume")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[resumefiles.Replacement]()
	if err != nil {
		return web.Fail(err)
	}
	in, err := form.Replacement()
	if err == nil {
		_, err = resumes.Replace(r, models.CurrentUser(r).ID, id, in)
	}
	if err != nil {
		return api.FormFailure(err, "file")
	}
	return web.Back()
}

// Upload is a PDF picked on the page.
type Upload struct {
	File      *web.Upload `json:"file"`
	Label     string      `json:"label"`
	IsDefault bool        `json:"isDefault"`
}

func (f *Upload) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File),
		rule.Field(&f.Label, rule.Required, rule.Max(120)),
	)
}

// Store uploads a CV; we read it into the profile (resumes.Upload).
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Upload]()
	if err != nil {
		return web.Fail(err)
	}
	pdf, err := resumeapi.ReadPDF(form.File)
	if err != nil {
		return api.FormFailure(err, "file")
	}
	in := resumes.New{Label: form.Label, Source: "uploaded", IsDefault: form.IsDefault, DefaultIfNone: true, FileName: form.File.Name, PDF: pdf}
	if _, err := resumes.Upload(r, models.CurrentUser(r).ID, in); err != nil {
		return api.FormFailure(err, "file")
	}
	return web.Back()
}

// Edit renames a CV or makes it the default.
type Edit struct {
	Label     validation.Sometimes[string] `json:"label"`
	IsDefault validation.Sometimes[bool]   `json:"isDefault"`
}

func (f *Edit) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Label, rule.Required, rule.Max(120)))
}

func Update(r *web.Request) *web.Response {
	id, err := api.ID(r, "resume")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Edit]()
	if err != nil {
		return web.Fail(err)
	}
	var c resumes.Change
	if v, ok := form.Label.Get(); ok {
		c.Label = &v
	}
	if v, ok := form.IsDefault.Get(); ok {
		c.IsDefault = &v
	}
	if _, err := resumes.Update(r, models.CurrentUser(r).ID, id, c); err != nil {
		return api.FormFailure(err, "label")
	}
	return web.Back()
}

// Read queues a failed CV's reading again.
func Read(r *web.Request) *web.Response {
	id, err := api.ID(r, "resume")
	if err != nil {
		return web.Fail(err)
	}
	if err := resumes.RetryReading(r, models.CurrentUser(r).ID, id); err != nil {
		return api.FormFailure(err, "resume")
	}
	return web.Back()
}

// Seen records that the person has looked at what the CV's reading added to the profile.
func Seen(r *web.Request) *web.Response {
	id, err := api.ID(r, "resume")
	if err != nil {
		return web.Fail(err)
	}
	if err := resumes.MarkAddedSeen(r, models.CurrentUser(r).ID, id); err != nil {
		return api.FormFailure(err, "resume")
	}
	return web.Back()
}

// Destroy deletes a CV and its file.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "resume")
	if err != nil {
		return web.Fail(err)
	}
	if err := resumes.Delete(r, models.CurrentUser(r).ID, id); err != nil {
		return api.FormFailure(err, "resume")
	}
	return web.Back()
}
