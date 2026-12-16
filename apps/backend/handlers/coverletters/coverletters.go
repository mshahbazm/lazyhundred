// Package coverletters is POST /v1/cover-letters: our AI writes a cover
// letter for the person to edit, for one job (a directory job, or a job
// page's text) or a general one, adapting their saved letter when there is
// one. Nothing is saved: the person keeps what they choose.
package coverletters

import (
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/api"
	"app/models"
	"app/writing"
)

// Write is the job the letter is for; neither field = a general letter.
type Write struct {
	JobID   *uuid.UUID `json:"jobId"`
	JobText string     `json:"jobText"`
}

func (f *Write) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.JobText, rule.Max(writing.PageMaxTextChars)),
	)
}

type letter struct {
	Letter string `json:"letter"`
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Write]()
	if err != nil {
		return web.Fail(err)
	}
	if err := writing.CoverLetterCap.Spend(r, models.CurrentUser(r)); err != nil {
		return web.Fail(err)
	}
	text, err := writing.CoverLetter(r, models.CurrentUser(r).ID, writing.CoverLetterInput{JobID: form.JobID, JobText: form.JobText})
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(letter{Letter: text})
}
