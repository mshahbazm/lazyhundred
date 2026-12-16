package forms

import (
	"context"
	"regexp"
	"time"

	"app/apply"
	"app/crawl/fetch"
	"app/crawl/text"
)

// Ashby: the hosted job page's own GraphQL endpoint gives the whole form.
//
//	POST https://jobs.ashbyhq.com/api/non-user-graphql?op=ApiJobPosting
//
// applicationForm is the form; surveyForms are the EEOC surveys
// (demographic). A question's id is its field path (_systemfield_email, or a
// UUID), which is also the input's name on the page.

const ashbyQuery = `query ApiJobPosting($organizationHostedJobsPageName: String!, $jobPostingId: String!) {
  jobPosting(organizationHostedJobsPageName: $organizationHostedJobsPageName, jobPostingId: $jobPostingId) {
    id
    applicationForm { sections { fieldEntries { ... on FormFieldEntry { id isRequired descriptionHtml field } } } }
    surveyForms { sections { fieldEntries { ... on FormFieldEntry { id isRequired descriptionHtml field } } } }
  }
}`

type ashbyForm struct {
	Sections []struct {
		FieldEntries []struct {
			IsRequired      bool    `json:"isRequired"`
			DescriptionHTML *string `json:"descriptionHtml"`
			Field           *struct {
				Path             string       `json:"path"`
				Title            string       `json:"title"`
				Type             string       `json:"type"`
				IsDeactivated    bool         `json:"isDeactivated"`
				SelectableValues []ashbyValue `json:"selectableValues"`
			} `json:"field"`
		} `json:"fieldEntries"`
	} `json:"sections"`
}

type ashbyValue struct {
	Label any `json:"label"`
	Value any `json:"value"`
}

type ashbyResponse struct {
	Data struct {
		JobPosting *struct {
			ApplicationForm *ashbyForm  `json:"applicationForm"`
			SurveyForms     []ashbyForm `json:"surveyForms"`
		} `json:"jobPosting"`
	} `json:"data"`
}

var ashbyTypes = map[string]string{
	"String":           "text",
	"Email":            "email",
	"Phone":            "phone",
	"Location":         "location",
	"File":             "file",
	"LongText":         "textarea",
	"Boolean":          "boolean",
	"ValueSelect":      "select",
	"MultiValueSelect": "multiselect",
	"Number":           "number",
	"Date":             "date",
}

var postingID = regexp.MustCompile(`^[0-9a-f-]{36}$`)

func readAshby(ctx context.Context, slug, posting string) ([]apply.Question, error) {
	if !text.IsSlug(slug) || !postingID.MatchString(posting) {
		return nil, nil // not a form we can find: unsupported, not worth retrying
	}
	body := map[string]any{
		"operationName": "ApiJobPosting",
		"variables":     map[string]string{"organizationHostedJobsPageName": slug, "jobPostingId": posting},
		"query":         ashbyQuery,
	}
	var res ashbyResponse
	err := client.JSON(ctx, "https://jobs.ashbyhq.com/api/non-user-graphql?op=ApiJobPosting", &res,
		fetch.PostJSON(body), fetch.Gap(500*time.Millisecond))
	if err != nil {
		return nil, err
	}
	job := res.Data.JobPosting
	if job == nil || job.ApplicationForm == nil {
		return nil, nil // gone, or not public
	}
	out := ashbyQuestions(*job.ApplicationForm, false)
	for _, survey := range job.SurveyForms {
		out = append(out, ashbyQuestions(survey, true)...)
	}
	return out, nil
}

func ashbyQuestions(form ashbyForm, demographic bool) []apply.Question {
	out := []apply.Question{}
	for _, section := range form.Sections {
		for _, entry := range section.FieldEntries {
			f := entry.Field
			if f == nil || f.Path == "" || f.Title == "" || f.IsDeactivated {
				continue
			}
			kind, ok := ashbyTypes[f.Type]
			if !ok {
				kind = "text"
			}
			description := ""
			if entry.DescriptionHTML != nil {
				description = *entry.DescriptionHTML
			}
			out = append(out, apply.NewQuestion(apply.QuestionInput{
				ID:          f.Path,
				Label:       f.Title,
				Description: description,
				Type:        kind,
				Required:    entry.IsRequired,
				Options: apply.OptionsOf(f.SelectableValues, func(v ashbyValue) (string, string) {
					return str(v.Label), str(v.Value)
				}),
				Demographic: demographic,
			}))
		}
	}
	return out
}
