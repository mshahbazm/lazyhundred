// Package pendinganswers is POST /v1/pending-questions/{question}/answer:
// the answer joins the bank and the question leaves the list, in one step.
package pendinganswers

import (
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/agents"
	"app/answers"
	"app/api"
	"app/models"
	"app/pendingquestions"
)

// Reply is the answer; for a question with options, one option's exact
// label (several, comma-separated, for multiselect).
type Reply struct {
	Answer         string `json:"answer"`
	AnswerType     string `json:"answerType"`
	ForThisJobOnly bool   `json:"forThisJobOnly"`
}

func (f *Reply) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Answer, rule.Required, rule.Max(20_000)),
		rule.Field(&f.AnswerType, rule.In(answers.Types...)),
	)
}

// Store answers the question. An AI app can't answer a demographic one.
func Store(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	form, err := r.Validate[Reply]()
	if err != nil {
		return web.Fail(err)
	}
	saved, err := pendingquestions.Answer(r, models.CurrentUser(r).ID, id, pendingquestions.Reply(form), agents.Is(r))
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(saved)
}
