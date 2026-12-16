// Package resumes is /v1/resumes: the person's CV files.
package resumes

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/directory"
	"app/models"
	"app/resumes"
)

// Index lists the CVs, without their text.
func Index(r *web.Request) *web.Response {
	// ?unfinished=true adds the CVs that have no PDF yet (resumes.List).
	list, err := resumes.List(r, models.CurrentUser(r).ID, r.URL.Query().Get("unfinished") == "true")
	if err != nil {
		return web.Fail(err)
	}
	return agents.List(r, list, func(item resumes.Resume) uuid.UUID { return item.ID })
}

// Show answers one CV with its text.
func Show(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	cv, err := resumes.Get(r, models.CurrentUser(r).ID, id)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv)
}

// Upload is POST /v1/resumes as multipart/form-data: a PDF `file`, plus
// fields. tags and content are JSON strings; isDefault is "true" or "false".
// text is a generated CV's text; with an uploaded CV it is ignored (older
// extensions sent what they read), since we read the file ourselves.
type Upload struct {
	File       *web.Upload `json:"file"`
	Label      string      `json:"label"`
	Source     string      `json:"source"`
	Tags       string      `json:"tags"`
	Text       string      `json:"text"`
	Content    string      `json:"content"`
	JobID      string      `json:"jobId"`
	TemplateID string      `json:"templateId"`
	IsDefault  string      `json:"isDefault"`
}

func (f *Upload) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.File, rule.Required, rule.File),
		rule.Field(&f.Label, rule.Required, rule.Max(120)),
		rule.Field(&f.Source, rule.Required, rule.In("uploaded", "generated")),
		rule.Field(&f.Tags, rule.Func(jsonOf[[]string](checkTags))),
		rule.Field(&f.Text, rule.Max(200_000)),
		rule.Field(&f.Content, rule.Func(jsonOf[map[string]any](nil))),
		rule.Field(&f.JobID, rule.UUID),
		rule.Field(&f.TemplateID, rule.In(resumes.TemplateIDs...)),
		rule.Field(&f.IsDefault, rule.In("true", "false")),
	)
}

// Store uploads a new CV.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Upload]()
	if err != nil {
		return web.Fail(err)
	}
	pdf, err := ReadPDF(form.File)
	if err != nil {
		return web.Fail(err)
	}
	in := resumes.New{
		Label: form.Label, Source: form.Source, Text: form.Text, IsDefault: form.IsDefault == "true",
		FileName: form.File.Name, PDF: pdf,
	}
	_ = json.Unmarshal([]byte(form.Tags), &in.Tags)
	_ = json.Unmarshal([]byte(form.Content), &in.Content)
	if form.JobID != "" {
		id := uuid.MustParse(form.JobID)
		ok, err := directory.CanOpen(r, id)
		if err != nil {
			return web.Fail(err)
		}
		if !ok {
			return web.Invalid("jobId", "No such job")
		}
		in.JobID = &id
	}
	if form.TemplateID != "" {
		in.TemplateID = &form.TemplateID
	}
	cv, err := resumes.Upload(r, models.CurrentUser(r).ID, in)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv).WithStatus(201)
}

// Edit is PATCH /v1/resumes/{resume}. The reading status is ours alone: a
// status sent (older extensions read CVs themselves) is accepted and ignored.
type Edit struct {
	Label     validation.Sometimes[string]   `json:"label"`
	Tags      validation.Sometimes[[]string] `json:"tags"`
	IsDefault validation.Sometimes[bool]     `json:"isDefault"`
	Status    validation.Sometimes[string]   `json:"status"`
}

func (f *Edit) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Label, rule.Required, rule.Max(120)),
		rule.Field(&f.Tags, rule.Max(20), rule.Each(rule.Required, rule.Max(40))),
		rule.Field(&f.Status, rule.In(resumes.Statuses...)),
	)
}

// Change maps the form to the CV's edit.
func (f Edit) Change() resumes.Change {
	var c resumes.Change
	if v, ok := f.Label.Get(); ok {
		c.Label = &v
	}
	if v, ok := f.Tags.Get(); ok {
		c.Tags, c.SetTags = v, true
	}
	if v, ok := f.IsDefault.Get(); ok {
		c.IsDefault = &v
	}
	return c
}

// Update edits a CV's label, tags or default.
func Update(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Edit]()
	if err != nil {
		return web.Fail(err)
	}
	cv, err := resumes.Update(r, models.CurrentUser(r).ID, id, form.Change())
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(cv)
}

// Destroy deletes a CV and its file.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := resumes.Delete(r, models.CurrentUser(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}

// ReadPDF is the uploaded file's bytes, refused over the size cap before
// it is read into memory.
func ReadPDF(file *web.Upload) ([]byte, error) {
	// Release the multipart file before PDF parsing or any network calls.
	// Laravel also removes it on request finish, including validation errors.
	defer func() {
		if err := os.Remove(file.Path()); err != nil && !os.IsNotExist(err) {
			slog.Warn("could not remove temporary CV, will retry at request finish")
		}
	}()
	if file.Size > resumes.MaxBytes {
		return nil, api.Fail(api.FileTooLarge, "A CV can be at most 10 MB")
	}
	f, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, resumes.MaxBytes+1))
}

// jsonOf checks that a field holds JSON of type T (and passes check, if any).
func jsonOf[T any](check func(T) string) func(context.Context, validation.Field) error {
	return func(_ context.Context, field validation.Field) error {
		text := field.String()
		if text == "" {
			return nil
		}
		var v T
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			return field.Fail("The :attribute field must be JSON of the right shape.")
		}
		if check != nil {
			if problem := check(v); problem != "" {
				return field.Fail(problem)
			}
		}
		return nil
	}
}

func checkTags(tags []string) string {
	if len(tags) > 20 {
		return "At most 20 tags."
	}
	for _, t := range tags {
		if t == "" || len([]rune(t)) > 40 {
			return "Each tag is 1 to 40 characters."
		}
	}
	return ""
}
