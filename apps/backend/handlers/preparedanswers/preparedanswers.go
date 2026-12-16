// Package preparedanswers saves the answers prepared for a job's form
// (PUT /v1/apply/jobs/{jobId}/answers): save_answers. An AI app's answers
// are the agent's; the person's own (the dashboard) are theirs.
package preparedanswers

import (
	"fmt"
	"uuid"

	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/api"
	"app/apply"
	"app/models"
	"app/prepared"
)

// Body is what save_answers sends. A null value removes the answer; all or nothing.
type Body struct {
	Answers []struct {
		QuestionID string       `json:"questionId"`
		Value      *apply.Value `json:"value"`
	} `json:"answers"`
	ResumeID    prepared.Field[uuid.UUID] `json:"resumeId"`
	CoverLetter prepared.Field[string]    `json:"coverLetter"`
}

// Input checks the body's sizes and turns it into the save.
func (b Body) Input() (prepared.SaveInput, validation.Errors) {
	var refused validation.Errors
	if len(b.Answers) > 200 {
		refused.Add("answers", "At most 200 answers")
	}
	in := prepared.SaveInput{ResumeID: b.ResumeID, CoverLetter: b.CoverLetter}
	for i, a := range b.Answers {
		if a.QuestionID == "" || len(a.QuestionID) > 300 {
			refused.Add(fmt.Sprintf("answers.%d.questionId", i), "An id of 1 to 300 characters")
		}
		if a.Value != nil && a.Value.TooLong() {
			refused.Add(fmt.Sprintf("answers.%d.value", i), "Too long")
		}
		in.Answers = append(in.Answers, prepared.AnswerInput{QuestionID: a.QuestionID, Value: a.Value})
	}
	if b.CoverLetter.Value != nil && len([]rune(*b.CoverLetter.Value)) > 20_000 {
		refused.Add("coverLetter", "At most 20000 characters")
	}
	return in, refused
}

// Update saves the answers and answers the form as it is now.
func Update(r *web.Request) *web.Response {
	body, err := r.JSON[Body]()
	if err != nil {
		return web.Fail(err)
	}
	in, refused := body.Input()
	if len(refused) > 0 {
		return web.InvalidErrors(refused)
	}
	jobID, err := api.ID(r, "jobId")
	if err != nil {
		return web.Fail(err)
	}
	form, err := prepared.SaveAnswers(r, models.CurrentUser(r).ID, jobID, in, prepared.Answerer(r))
	if err != nil {
		return web.Fail(err)
	}
	return api.OK(form)
}
