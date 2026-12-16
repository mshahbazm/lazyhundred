// Package pageanswers is POST /v1/apply/page-answers: our AI's answers for
// the fields of a form the person has open that nothing we know filled, and
// corrections to filled ones (the extension marks each "AI-filled, check
// it"). Nothing is saved: the person checks the page and presses submit.
package pageanswers

import (
	"fmt"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/ai/tasks"
	"app/api"
	"app/models"
	"app/writing"
)

// Body is the page's form: the fields, the filled ones to check, and the job.
type Body struct {
	Fields   []tasks.QuestionField `json:"fields"`
	Verify   []tasks.FilledField   `json:"verify"`
	JobID    *uuid.UUID            `json:"jobId"`
	PageURL  string                `json:"pageUrl"`
	PageText string                `json:"pageText"`
}

// Store answers what it can (an answer the facts can't give is null).
func Store(r *web.Request) *web.Response {
	body, err := r.JSON[Body]()
	if err != nil {
		return web.Fail(err)
	}
	if refused := check(body); len(refused) > 0 {
		return web.InvalidErrors(refused)
	}
	result, err := writing.AnswerPage(r, models.CurrentUser(r).ID, writing.PageInput{
		Fields: body.Fields, Verify: body.Verify, JobID: body.JobID, PageURL: body.PageURL, PageText: body.PageText,
	})
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(result)
}

func check(b Body) validation.Errors {
	var refused validation.Errors
	if len(b.Fields) > writing.PageMaxFields {
		refused.Add("fields", fmt.Sprintf("At most %d fields", writing.PageMaxFields))
	}
	if len(b.Verify) > writing.PageMaxFields {
		refused.Add("verify", fmt.Sprintf("At most %d fields", writing.PageMaxFields))
	}
	if len([]rune(b.PageText)) > writing.PageMaxTextChars {
		refused.Add("pageText", fmt.Sprintf("At most %d characters", writing.PageMaxTextChars))
	}
	if len(b.PageURL) > 2000 {
		refused.Add("pageUrl", "At most 2000 characters")
	}
	seen := map[int]bool{}
	for i, f := range b.Fields {
		checkField(&refused, fmt.Sprintf("fields.%d", i), f.Question, f.Kind, f.Options)
		if seen[f.ID] {
			refused.Add(fmt.Sprintf("fields.%d.id", i), "Already used by another field")
		}
		seen[f.ID] = true
	}
	seen = map[int]bool{}
	for i, f := range b.Verify {
		at := fmt.Sprintf("verify.%d", i)
		checkField(&refused, at, f.Question, f.Kind, f.Options)
		if len([]rune(f.CurrentValue)) > 20_000 {
			refused.Add(at+".currentValue", "At most 20000 characters")
		}
		if seen[f.ID] {
			refused.Add(at+".id", "Already used by another field")
		}
		seen[f.ID] = true
	}
	return refused
}

func checkField(refused *validation.Errors, at, question, kind string, options []string) {
	if len([]rune(question)) > 2000 {
		refused.Add(at+".question", "At most 2000 characters")
	}
	if kind == "" || len(kind) > 40 {
		refused.Add(at+".kind", "A kind of 1 to 40 characters")
	}
	if len(options) > 500 {
		refused.Add(at+".options", "At most 500 options")
	}
	for _, o := range options {
		if len([]rune(o)) > 500 {
			refused.Add(at+".options", "Each option at most 500 characters")
			break
		}
	}
}
