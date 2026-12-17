// Package fitevidence is POST /jobs/{job}/fit/evidence in the dashboard (and POST /v1/fit-evidence for the extension): a
// Pro person says what they did about a gap in their fit, and it is added to
// their profile (package evidence). A failure reaches the page under "evidence".
package fitevidence

import (
	"errors"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/ai/tasks"
	"app/api"
	"app/evidence"
	"app/models"
)

type Form struct {
	Gap   string `json:"gap"`
	Said  string `json:"said"`
	Where string `json:"where"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Said, rule.Required, rule.Max(tasks.AddExperienceMaxChars)),
		rule.Field(&f.Gap, rule.Max(1000)),
		rule.Field(&f.Where, rule.Max(100)),
	)
}

// Create is POST /v1/fit-evidence for the extension: the same, answering what was added.
func Create(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	added, err := evidence.Add(r, models.CurrentUser(r), form.Gap, form.Said, form.WhereOrAuto())
	if errors.Is(err, tasks.ErrInvalid) {
		return web.Fail(api.Invalid("said", "Say what you did in a few sentences"))
	}
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(struct {
		WorkID string `json:"workId"`
		Bullet string `json:"bullet"`
	}{added.WorkID, added.Bullet})
}

func (f *Form) WhereOrAuto() string {
	if f.Where == "" {
		return tasks.WhereAuto
	}
	return f.Where
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := evidence.Add(r, models.CurrentUser(r), form.Gap, form.Said, form.WhereOrAuto()); err != nil {
		if errors.Is(err, tasks.ErrInvalid) {
			return web.Invalid("evidence", string(api.ValidationFailed))
		}
		return api.FormFailure(err, "evidence")
	}
	return web.Back()
}
