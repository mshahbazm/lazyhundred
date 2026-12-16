package forms

import (
	"context"
	"regexp"
	"time"

	"app/apply"
	"app/crawl/fetch"
)

// Workable: the hosted apply page loads its form from a public endpoint.
//
//	GET https://apply.workable.com/api/v1/jobs/{shortcode}/form
//
// Sections of fields; a field's id (firstname, QA_123) is also the input's
// name on the page. Dropdown options are {name: <id>, value: <label>}.
// Repeating groups (education, experience) are left to the person and their CV.

type workableField struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Required     bool   `json:"required"`
	Helper       string `json:"helper"`
	MaxLength    int    `json:"maxLength"`
	Type         string `json:"type"`
	SingleOption *bool  `json:"singleOption"`
	Options      []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"options"`
	Fields []any `json:"fields"`
}

var workableTypes = map[string]string{
	"text":      "text",
	"email":     "email",
	"phone":     "phone",
	"file":      "file",
	"paragraph": "textarea",
	"boolean":   "boolean",
	"date":      "date",
	"number":    "number",
	"numeric":   "number",
	"multiple":  "multiselect",
}

var shortcode = regexp.MustCompile(`(?i)^[A-Z0-9]{6,20}$`)

func readWorkable(ctx context.Context, code string) ([]apply.Question, error) {
	if !shortcode.MatchString(code) {
		return nil, nil // not a form we can find: unsupported, not worth retrying
	}
	var sections []struct {
		Fields []workableField `json:"fields"`
	}
	if err := client.JSON(ctx, "https://apply.workable.com/api/v1/jobs/"+code+"/form", &sections, fetch.Gap(time.Second)); err != nil {
		return nil, err
	}
	out := []apply.Question{}
	for _, section := range sections {
		for _, f := range section.Fields {
			if f.ID == "" || f.Label == "" || f.Fields != nil {
				continue // a repeating group
			}
			kind := workableTypes[f.Type]
			if f.Type == "dropdown" {
				kind = "select"
				if f.SingleOption != nil && !*f.SingleOption {
					kind = "multiselect"
				}
			}
			if kind == "" {
				continue
			}
			var options []apply.Option
			for _, o := range f.Options {
				if o.Value == "" {
					continue
				}
				value := o.Name
				if value == "" {
					value = o.Value
				}
				options = append(options, apply.Option{Label: o.Value, Value: value})
			}
			out = append(out, apply.NewQuestion(apply.QuestionInput{
				ID:          f.ID,
				Label:       f.Label,
				Description: f.Helper,
				Type:        kind,
				Required:    f.Required,
				MaxLength:   f.MaxLength,
				Options:     options,
			}))
		}
	}
	return out, nil
}
