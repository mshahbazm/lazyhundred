// Package pendingquestions is /v1/pending-questions: questions met while
// filling that have no answer yet.
package pendingquestions

import (
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/agents"
	"app/api"
	"app/apply"
	"app/models"
	"app/pendingquestions"
)

// Index lists the waiting questions. Through an AI app: never demographic ones.
func Index(r *web.Request) *web.Response {
	list, err := pendingquestions.List(r, models.CurrentUser(r).ID, agents.Is(r))
	if err != nil {
		return web.Fail(err)
	}
	return agents.List(r, list, func(item pendingquestions.Question) uuid.UUID { return item.ID })
}

// Sighting is POST /v1/pending-questions.
type Sighting struct {
	Question     string   `json:"question"`
	FieldContext string   `json:"fieldContext"`
	Type         string   `json:"type"`
	Options      []string `json:"options"`
	JobURL       string   `json:"jobUrl"`
}

func (f *Sighting) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Question, rule.Required, rule.Max(2000)),
		rule.Field(&f.FieldContext, rule.Max(500)),
		rule.Field(&f.Type, rule.In(apply.QuestionTypes...)),
		rule.Field(&f.Options, rule.Max(200), rule.Each(rule.Required, rule.Max(500))),
		rule.Field(&f.JobURL, rule.URL, rule.Max(2000)),
	)
}

// Store keeps a question for later; the same question again returns its row.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[Sighting]()
	if err != nil {
		return web.Fail(err)
	}
	q, err := pendingquestions.Add(r, models.CurrentUser(r).ID, pendingquestions.Sighting(form))
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(q)
}

// Destroy dismisses a question. An AI app can't dismiss a demographic one.
func Destroy(r *web.Request) *web.Response {
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	if err := pendingquestions.Dismiss(r, models.CurrentUser(r).ID, id, agents.Is(r)); err != nil {
		return web.Fail(err)
	}
	return api.OK(nil)
}
