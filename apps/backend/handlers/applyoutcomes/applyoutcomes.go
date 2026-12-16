// Package applyoutcomes takes what the extension saw happen to an
// application (POST /v1/apply/queue/{id}/outcome).
package applyoutcomes

import (
	"fmt"
	"slices"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/api"
	"app/apply"
	"app/models"
	"app/prepared"
)

type outcome struct {
	Outcome string `json:"outcome"`
	Reason  string `json:"reason"`
	Answers []struct {
		QuestionID string      `json:"questionId"`
		Value      apply.Value `json:"value"`
	} `json:"answers"`
	Extra []struct {
		Question string `json:"question"`
		Value    string `json:"value"`
	} `json:"extra"`
	ResumeID *uuid.UUID `json:"resumeId"`
}

// Store records the outcome: submitted, skipped, needs_you, failed, or release.
func Store(r *web.Request) *web.Response {
	body, err := r.JSON[outcome]()
	if err != nil {
		return web.Fail(err)
	}
	if refused := check(body); len(refused) > 0 {
		return web.InvalidErrors(refused)
	}
	o := prepared.Outcome{Kind: body.Outcome, Reason: body.Reason, ResumeID: body.ResumeID}
	for _, a := range body.Answers {
		o.Answers = append(o.Answers, prepared.SentAnswer{QuestionID: a.QuestionID, Value: a.Value})
	}
	for _, e := range body.Extra {
		o.Extra = append(o.Extra, prepared.Extra{Question: e.Question, Value: e.Value})
	}
	id, err := api.ID(r, "id")
	if err != nil {
		return web.Fail(err)
	}
	item, err := prepared.RecordOutcome(r, models.CurrentUser(r).ID, id, o)
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(item)
}

func check(o outcome) validation.Errors {
	var refused validation.Errors
	switch o.Outcome {
	case "submitted":
		if len(o.Answers) > 200 {
			refused.Add("answers", "At most 200 answers")
		}
		if len(o.Extra) > 100 {
			refused.Add("extra", "At most 100 fields")
		}
		for i, a := range o.Answers {
			if a.QuestionID == "" || len(a.QuestionID) > 300 {
				refused.Add(fmt.Sprintf("answers.%d.questionId", i), "An id of 1 to 300 characters")
			}
			if a.Value.TooLong() {
				refused.Add(fmt.Sprintf("answers.%d.value", i), "Too long")
			}
		}
		for i, e := range o.Extra {
			if len([]rune(e.Question)) > 2000 || len([]rune(e.Value)) > 20_000 {
				refused.Add(fmt.Sprintf("extra.%d", i), "Too long")
			}
		}
	case "needs_you":
		if !slices.Contains(prepared.NeedsYouReasons, o.Reason) {
			refused.Add("reason", "Unknown reason")
		}
	case "failed":
		if !slices.Contains(prepared.FailReasons, o.Reason) {
			refused.Add("reason", "Unknown reason")
		}
	case "skipped", "release":
	default:
		refused.Add("outcome", "One of submitted, skipped, needs_you, failed, release")
	}
	return refused
}
