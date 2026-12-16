// Package answers is the answer bank: /v1/answers.
package answers

import (
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/agents"
	"app/answers"
	"app/api"
	"app/models"
)

// Index lists the answers. Through an AI app: never demographic ones.
func Index(r *web.Request) *web.Response {
	list, err := answers.List(r, models.CurrentUser(r).ID, agents.Is(r))
	if err != nil {
		return web.Fail(err)
	}
	return agents.List(r, list, func(item answers.Answer) uuid.UUID { return item.ID })
}

// SaveAnswer is PUT /v1/answers: saves by question.
type SaveAnswer struct {
	Question   string                        `json:"question"`
	Answer     string                        `json:"answer"`
	Polished   validation.Sometimes[*string] `json:"polished"`
	AnswerType string                        `json:"answerType"`
	ForJobURL  string                        `json:"forJobUrl"`
}

func (f *SaveAnswer) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Question, rule.Required, rule.Max(2000)),
		rule.Field(&f.Answer, rule.Max(20_000)),
		rule.Field(&f.Polished, rule.Max(20_000)),
		rule.Field(&f.AnswerType, rule.In(answers.Types...)),
		rule.Field(&f.ForJobURL, rule.URL, rule.Max(2000)),
	)
}

// Store saves an answer by its question: the same normalized question (and
// job page) updates the row it has.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[SaveAnswer]()
	if err != nil {
		return web.Fail(err)
	}
	if agents.Is(r) {
		if err := answers.RefuseDemographic(form.Question); err != nil {
			return web.Fail(err)
		}
	}
	in := answers.Input{Question: form.Question, Answer: form.Answer, AnswerType: form.AnswerType, ForJobURL: form.ForJobURL}
	if polished, sent := form.Polished.Get(); sent {
		in.Polished, in.SetPolished = polished, true
	}
	saved, err := answers.Save(r, models.CurrentUser(r).ID, in)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(saved)
}

// Edit is PATCH /v1/answers/{answer}.
type Edit struct {
	Answer     validation.Sometimes[string]  `json:"answer"`
	Polished   validation.Sometimes[*string] `json:"polished"`
	AnswerType validation.Sometimes[string]  `json:"answerType"`
}

func (f *Edit) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Answer, rule.Max(20_000)),
		rule.Field(&f.Polished, rule.Max(20_000)),
		rule.Field(&f.AnswerType, rule.In(answers.Types...)),
	)
}

// Change maps the form to the bank's edit.
func (f Edit) Change() answers.Change {
	var c answers.Change
	if v, ok := f.Answer.Get(); ok {
		c.Answer = &v
	}
	if v, ok := f.Polished.Get(); ok {
		c.Polished, c.SetPolished = v, true
	}
	if v, ok := f.AnswerType.Get(); ok && v != "" {
		c.AnswerType = &v
	}
	return c
}

// Update edits a saved answer.
func Update(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Edit]()
	if err != nil {
		return web.Fail(err)
	}
	saved, err := answers.Update(r, models.CurrentUser(r).ID, id, form.Change())
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(saved)
}

// Destroy deletes a saved answer.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := answers.Delete(r, models.CurrentUser(r).ID, id); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}
