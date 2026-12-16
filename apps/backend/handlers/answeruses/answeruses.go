// Package answeruses is POST /v1/answers/{answer}/used: a saved answer was
// filled into a form.
package answeruses

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/answers"
	"app/api"
	"app/models"
)

// Use is where it was used, when known.
type Use struct {
	JobURL string `json:"jobUrl"`
}

func (f *Use) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.JobURL, rule.URL, rule.Max(2000)))
}

// Store counts one more use, now, on the job page.
func Store(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Use]()
	if err != nil {
		return web.Fail(err)
	}
	saved, err := answers.MarkUsed(r, models.CurrentUser(r).ID, id, form.JobURL)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(saved)
}
