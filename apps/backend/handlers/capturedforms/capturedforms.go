// Package capturedforms takes the form the extension found on the page
// (POST /v1/apply/queue/{id}/captured), when it couldn't be read ahead of
// time or changed.
package capturedforms

import (
	"fmt"
	"slices"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/api"
	"app/apply"
	"app/models"
	"app/prepared"
)

type captured struct {
	Questions []apply.Question `json:"questions"`
}

// Store prefills the captured form again and answers the plan.
func Store(r *web.Request) *web.Response {
	body, err := r.JSON[captured]()
	if err != nil {
		return web.Fail(err)
	}
	if refused := check(body.Questions); len(refused) > 0 {
		return web.InvalidErrors(refused)
	}
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	plan, err := prepared.Capture(r, models.CurrentUser(r).ID, id, body.Questions)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(plan)
}

func check(questions []apply.Question) validation.Errors {
	var refused validation.Errors
	if len(questions) > 150 {
		refused.Add("questions", "At most 150 questions")
		return refused
	}
	seen := map[string]bool{}
	for i, q := range questions {
		at := fmt.Sprintf("questions.%d", i)
		if q.ID == "" || len(q.ID) > 300 {
			refused.Add(at+".id", "An id of 1 to 300 characters")
		}
		// Answers are keyed by id: two questions with one id would merge.
		if seen[q.ID] {
			refused.Add(at+".id", "Already used by another question")
		}
		seen[q.ID] = true
		if q.Description != nil && len([]rune(*q.Description)) > 5000 {
			refused.Add(at+".description", "At most 5000 characters")
		}
		if len([]rune(q.Label)) > 2000 {
			refused.Add(at+".label", "At most 2000 characters")
		}
		if !slices.Contains(apply.QuestionTypes, q.Type) {
			refused.Add(at+".type", "Unknown question type")
		}
		if len(q.Options) > 500 {
			refused.Add(at+".options", "At most 500 options")
		}
		for _, o := range q.Options {
			if len([]rune(o.Label)) > 500 || len([]rune(o.Value)) > 500 {
				refused.Add(at+".options", "Each option at most 500 characters")
				break
			}
		}
		if q.MaxLength != nil && *q.MaxLength <= 0 {
			refused.Add(at+".maxLength", "A positive number")
		}
	}
	return refused
}
