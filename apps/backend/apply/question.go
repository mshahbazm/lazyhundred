package apply

import (
	"regexp"
	"strings"

	"app/crawl/text"
)

// Building one Question, the same way for every ATS (and for a form the
// extension captured): what it is (a well-known field like email, or a
// question) and whether it is demographic.

// QuestionInput is a question as an ATS (or the page) gives it.
type QuestionInput struct {
	ID          string
	Label       string
	Description string
	Type        string
	Required    bool
	Options     []Option
	MaxLength   int
	// Demographic: known to be from where it sits (an EEO section).
	Demographic bool
}

// roleByID are field names that are the same well-known field on every form that uses them.
var roleByID = map[string]string{
	"first_name":                "first_name",
	"firstname":                 "first_name",
	"last_name":                 "last_name",
	"lastname":                  "last_name",
	"name":                      "full_name", // Lever
	"_systemfield_name":         "full_name", // Ashby
	"email":                     "email",
	"_systemfield_email":        "email",
	"phone":                     "phone",
	"location":                  "location",
	"_systemfield_location":     "location",
	"org":                       "current_company", // Lever
	"urls[LinkedIn]":            "linkedin",
	"urls[GitHub]":              "github",
	"urls[Portfolio]":           "website",
	"resume":                    "resume",
	"_systemfield_resume":       "resume",
	"cover_letter":              "cover_letter",
	"_systemfield_cover_letter": "cover_letter",
}

var booleanOptions = []Option{{Label: "Yes", Value: "true"}, {Label: "No", Value: "false"}}

var (
	linkedIn = regexp.MustCompile(`(?i)linked\s*in`)
	gitHub   = regexp.MustCompile(`(?i)git\s*hub`)
	userName = regexp.MustCompile(`(?i)user\s*name`)
	pronoun  = regexp.MustCompile(`(?i)pronoun`)
)

// NewQuestion builds a question by our rules.
func NewQuestion(in QuestionInput) Question {
	label := clip(strings.TrimSpace(squashSpace.ReplaceAllString(in.Label, " ")), 2000)
	q := Question{
		ID:       in.ID,
		Label:    label,
		Type:     in.Type,
		Required: in.Required,
		// Pronouns too: like sex and nationality, they stay with the person.
		Demographic: in.Demographic || IsDemographic(label) || pronoun.MatchString(label),
	}
	if in.Description != "" {
		if d := clip(text.HTMLToText(in.Description), 4000); d != "" {
			q.Description = &d
		}
	}
	switch {
	case in.Type == "boolean" && len(in.Options) == 0:
		q.Options = booleanOptions
	case hasOptions(q):
		q.Options = in.Options[:min(len(in.Options), 500)]
		if q.Options == nil {
			q.Options = []Option{}
		}
	}
	if in.MaxLength > 0 {
		n := in.MaxLength
		q.MaxLength = &n
	}
	if role := roleFor(in.ID, label, in.Type); role != "" {
		q.Role = &role
	}
	return q
}

// OptionsOf reads an ATS's {label, value} pairs (values may be numbers).
func OptionsOf[T any](values []T, pair func(T) (label string, value string)) []Option {
	var out []Option
	for _, v := range values {
		label, value := pair(v)
		label = strings.TrimSpace(label)
		if label == "" {
			continue
		}
		if value == "" {
			value = label
		}
		out = append(out, Option{Label: label, Value: value})
	}
	return out
}

func roleFor(id, label, kind string) string {
	if role, ok := roleByID[id]; ok {
		return role
	}
	switch kind {
	case "file":
		switch {
		case ResumeFile.MatchString(label):
			return "resume"
		case CoverLetterFile.MatchString(label):
			return "cover_letter"
		}
		return ""
	case "email":
		return "email"
	case "phone":
		return "phone"
	}
	// "LinkedIn Profile", "Please share your LinkedIn profile URL": the link, not a question about it.
	plain := (kind == "text" || kind == "textarea" || kind == "url") && len([]rune(label)) <= 80 && !NeedsContext(label)
	switch {
	case plain && linkedIn.MatchString(label):
		return "linkedin"
	case plain && gitHub.MatchString(label) && !userName.MatchString(label):
		return "github"
	}
	return ""
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
