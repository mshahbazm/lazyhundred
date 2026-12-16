package forms

import (
	"context"
	"net/url"
	"regexp"
	"time"

	"app/apply"
	"app/crawl/fetch"
	"app/crawl/text"
)

// Greenhouse: the job board API gives the whole form.
//
//	GET https://boards-api.greenhouse.io/v1/boards/{slug}/jobs/{id}?questions=true
//
// `questions` and `location_questions` are the form; `compliance` (EEOC) and
// `demographic_questions` are demographic. A question's id is its first
// field's name (first_name, question_123), which is also the input's name on
// the page.

type ghField struct {
	Name   string    `json:"name"`
	Type   string    `json:"type"`
	Values []ghValue `json:"values"`
}

type ghValue struct {
	Label any `json:"label"`
	Value any `json:"value"`
}

type ghQuestion struct {
	Label       string    `json:"label"`
	Required    bool      `json:"required"`
	Description *string   `json:"description"`
	Fields      []ghField `json:"fields"`
}

type ghDemographic struct {
	ID            any              `json:"id"`
	Label         string           `json:"label"`
	Required      bool             `json:"required"`
	AnswerType    string           `json:"answer_type"`
	AnswerOptions []ghAnswerOption `json:"answer_options"`
}

type ghAnswerOption struct {
	ID    any    `json:"id"`
	Label string `json:"label"`
}

type ghForm struct {
	Questions         []ghQuestion `json:"questions"`
	LocationQuestions []ghQuestion `json:"location_questions"`
	Compliance        []struct {
		Questions []ghQuestion `json:"questions"`
	} `json:"compliance"`
	DemographicQuestions *struct {
		Questions []ghDemographic `json:"questions"`
	} `json:"demographic_questions"`
}

var ghTypes = map[string]string{
	"input_text":                "text",
	"textarea":                  "textarea",
	"input_file":                "file",
	"multi_value_single_select": "select",
	"multi_value_multi_select":  "multiselect",
}

var digits = regexp.MustCompile(`^\d+$`)

func readGreenhouse(ctx context.Context, slug, jobID string) ([]apply.Question, error) {
	if !text.IsSlug(slug) || !digits.MatchString(jobID) {
		return nil, nil // not a form we can find: unsupported, not worth retrying
	}
	var form ghForm
	address := "https://boards-api.greenhouse.io/v1/boards/" + url.PathEscape(slug) + "/jobs/" + jobID + "?questions=true"
	if err := client.JSON(ctx, address, &form, fetch.Gap(500*time.Millisecond)); err != nil {
		return nil, err
	}
	out := []apply.Question{}
	add := func(qs []ghQuestion, demographic bool) {
		for _, q := range qs {
			if question, ok := ghQuestionOf(q, demographic); ok {
				out = append(out, question)
			}
		}
	}
	add(form.Questions, false)
	add(form.LocationQuestions, false)
	for _, c := range form.Compliance {
		add(c.Questions, true)
	}
	if form.DemographicQuestions != nil {
		for _, d := range form.DemographicQuestions.Questions {
			if d.Label == "" {
				continue
			}
			kind := "select"
			if d.AnswerType == "multi_value_multi_select" {
				kind = "multiselect"
			}
			id := str(d.ID)
			if id == "" {
				id = d.Label
			}
			out = append(out, apply.NewQuestion(apply.QuestionInput{
				ID:       "demographic_" + id,
				Label:    d.Label,
				Type:     kind,
				Required: d.Required,
				Options: apply.OptionsOf(d.AnswerOptions, func(o ghAnswerOption) (string, string) {
					return o.Label, str(o.ID)
				}),
				Demographic: true,
			}))
		}
	}
	return out, nil
}

func ghQuestionOf(q ghQuestion, demographic bool) (apply.Question, bool) {
	var field *ghField
	for i := range q.Fields {
		if q.Fields[i].Type != "input_hidden" {
			field = &q.Fields[i]
			break
		}
	}
	if field == nil || q.Label == "" {
		return apply.Question{}, false
	}
	kind, ok := ghTypes[field.Type]
	if !ok {
		return apply.Question{}, false
	}
	description := ""
	if q.Description != nil {
		description = *q.Description
	}
	return apply.NewQuestion(apply.QuestionInput{
		ID:          field.Name,
		Label:       q.Label,
		Description: description,
		Type:        kind,
		Required:    q.Required,
		Options: apply.OptionsOf(field.Values, func(v ghValue) (string, string) {
			return str(v.Label), str(v.Value)
		}),
		Demographic: demographic,
	}), true
}
