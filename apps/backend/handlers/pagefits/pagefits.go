// Package pagefits is POST /v1/page-fit: how well the job on a page fits the
// signed-in person (package fit), from the page's text the extension sends
// (`{ url?, text, depth }`; without url, text the person pasted). A page that
// is a job in our directory is scored as that job.
package pagefits

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/fit"
	"app/handlers/jobs"
	"app/models"
)

// Form is a job page: its address and its text.
type Form struct {
	Depth string `json:"depth"`
	URL   string `json:"url"`
	Text  string `json:"text"`
}

func (f *Form) Rules() validation.Rules {
	return validation.For(f,
		fit.DepthRule(&f.Depth),
		rule.Field(&f.URL, rule.URL, rule.Max(2000)),
		// Shorter than a posting's first lines is no job to judge; the AI
		// reads at most 24k characters of it.
		rule.Field(&f.Text, rule.Required, rule.Min(80), rule.Max(100_000)),
	)
}

// Store is the person's fit for the page's job: the stored one while
// current, else worked out now.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Form]()
	if err != nil {
		return web.Fail(err)
	}
	target, err := fit.ForPage(r, jobs.Reader(r), form.URL, form.Text)
	if err != nil {
		return web.Fail(err)
	}
	result, err := fit.Score(r, models.CurrentUser(r), target, fit.DepthOf(form.Depth))
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(result)
}
