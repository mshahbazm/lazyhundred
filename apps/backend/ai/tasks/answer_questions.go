package tasks

// The reasoning behind form filling. The rule-based filler handles every field
// it is certain about; the rest (odd phrasings, other languages, dropdown
// wording, answers composed from several facts) come here as one batched call,
// along with the filled fields it was unsure of, to verify.
//
// The truth rule is absolute: answers come only from the profile, the saved
// letter and saved answers. A field the facts can't answer comes back null and
// stays with the person.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// jobContextMaxChars cuts long job descriptions: enough for employer and role details.
	jobContextMaxChars = 16_000
	// answerQuestionsMaxOutputTokens: a batch of form answers (some short essays), plus room for reasoning.
	answerQuestionsMaxOutputTokens = 12_000
	// Input caps, so a big form or a long answer history can't overflow the model's context.
	maxFields       = 60
	maxSavedAnswers = 80
	maxTextChars    = 4_000
	// maxOptions is room for the longest real dropdowns (every country, every nationality).
	maxOptions     = 500
	maxLetterChars = 12_000
)

// QuestionField is a field the filler couldn't answer.
type QuestionField struct {
	ID       int    `json:"id"`
	Question string `json:"question"`
	// Kind is "text", "textarea", "select", "radio", "checkbox", …
	Kind string `json:"kind"`
	// Options are, for select/radio, the EXACT visible option texts.
	Options   []string `json:"options,omitempty"`
	Required  bool     `json:"required,omitempty"`
	MaxLength int      `json:"maxLength,omitempty"`
}

// FilledField is an already-filled field whose value carries doubt (fuzzy match, option pick).
type FilledField struct {
	ID           int      `json:"id"`
	Question     string   `json:"question"`
	Kind         string   `json:"kind"`
	Options      []string `json:"options,omitempty"`
	MaxLength    int      `json:"maxLength,omitempty"`
	CurrentValue string   `json:"currentValue"`
}

// SavedAnswer is an answer the person saved earlier, from any application.
type SavedAnswer struct {
	JobURL   string `json:"jobUrl,omitempty"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type AnswerQuestionsRequest struct {
	Fields       []QuestionField `json:"fields"`
	Verify       []FilledField   `json:"verify"`
	SavedAnswers []SavedAnswer   `json:"savedAnswers"`
	// JobContext is the job posting's text, when known. Employer and role
	// details only, never the person's experience.
	JobContext string `json:"jobContext,omitempty"`
}

type Answer struct {
	ID int `json:"id"`
	// Value is the exact text to fill, or nil when the facts can't answer.
	Value *string `json:"value"`
}

type Correction struct {
	ID    int    `json:"id"`
	Value string `json:"value"`
}

type AnswerQuestionsResult struct {
	Results     []Answer     `json:"results"`
	Corrections []Correction `json:"corrections"`
}

var answersSchema = schema.Object(
	schema.Field("results", schema.Array(schema.Object(
		schema.Field("id", schema.Integer()),
		schema.Field("value", schema.String().Nullable().Describe("Exact text to fill (option fields: one of the given options), or null when the facts can't answer")),
	))),
	schema.Field("corrections", schema.Array(schema.Object(
		schema.Field("id", schema.Integer()),
		schema.Field("value", schema.String().Describe("The right value per the facts (option fields: one of the options)")),
	))),
)

// AnswerQuestions answers what it can. Any failure of the model leaves every
// field with the person (an empty result), as if AI had nothing to add.
// profile may be nil.
func AnswerQuestions(ctx context.Context, g generate.Generator, caller *generate.Caller, profile *ai.Profile, req AnswerQuestionsRequest) (AnswerQuestionsResult, error) {
	nothing := AnswerQuestionsResult{Results: []Answer{}, Corrections: []Correction{}}

	// Demographic and EEO questions never reach the model: they stay with the person.
	fields := []QuestionField{}
	for _, f := range req.Fields {
		if !isDemographic(f.Question) && len(fields) < maxFields {
			f.Question, f.Options = clip(f.Question, maxTextChars), clipOptions(f.Options)
			fields = append(fields, f)
		}
	}
	verify := []FilledField{}
	for _, f := range req.Verify {
		if !isDemographic(f.Question) && len(verify) < maxFields {
			f.Question, f.Options = clip(f.Question, maxTextChars), clipOptions(f.Options)
			verify = append(verify, f)
		}
	}
	if len(fields) == 0 && len(verify) == 0 {
		return nothing, nil
	}
	type savedAnswer struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	}
	saved := []savedAnswer{}
	for _, a := range req.SavedAnswers {
		if !isDemographic(a.Question) && len(saved) < maxSavedAnswers {
			saved = append(saved, savedAnswer{clip(a.Question, maxTextChars), clip(a.Answer, maxTextChars)})
		}
	}

	var writingReference string
	var applying *ai.ApplyingProfile
	if profile != nil {
		writingReference = clip(strings.TrimSpace(profile.CoverLetter), maxLetterChars)
		view := ai.ForApplying(*profile)
		applying = &view
	}
	prompt := prompts.AnswerQuestions
	if writingReference != "" {
		prompt = prompts.AnswerQuestionsWithLetter
	}
	fieldsByID := make(map[int]QuestionField, len(fields))
	for _, f := range fields {
		fieldsByID[f.ID] = f
	}
	verifyByID := make(map[int]FilledField, len(verify))
	for _, f := range verify {
		verifyByID[f.ID] = f
	}

	input, err := inputJSON(struct {
		Fields           []QuestionField     `json:"fields"`
		VerifyFilled     []FilledField       `json:"verifyFilled"`
		WritingReference string              `json:"writingReference,omitempty"`
		JobContext       string              `json:"jobContext"`
		Profile          *ai.ApplyingProfile `json:"profile"`
		SavedAnswers     []savedAnswer       `json:"savedAnswers"`
	}{fields, verify, writingReference, clip(req.JobContext, jobContextMaxChars), applying, saved})
	if err != nil {
		return nothing, err
	}
	answers, err := generate.Generate(ctx, g, caller, generate.Call[AnswerQuestionsResult]{
		Prompt:          prompt,
		Input:           input,
		Output:          answersSchema,
		Check:           func(v AnswerQuestionsResult) string { return checkIDs(v, fieldsByID, verifyByID) },
		MaxOutputTokens: answerQuestionsMaxOutputTokens,
	})
	if errors.Is(err, generate.ErrFailed) {
		return nothing, nil
	}
	if err != nil {
		return nothing, err
	}
	return keepFitting(answers, fieldsByID, verifyByID), nil
}

// demographic matches demographic and EEO questions: never answered by the
// model, and their saved answers never sent to it.
var demographic = regexp.MustCompile(`(?i)\b(gender|transgender|sex|sexual orientation|lgbt\w*|race|racial|ethnic|ethnicity|hispanic|latin[aox]|caste|date of birth|birth ?date|age|veterans?|military status|disability|disabilities|disabled|pronouns?|nationality|religion|religious|marital status)\b`)

func isDemographic(question string) bool { return demographic.MatchString(question) }

func clipOptions(options []string) []string {
	return options[:min(len(options), maxOptions)]
}

// checkIDs: every answer must be for a field we asked about, once. A broken id list is retried.
func checkIDs(v AnswerQuestionsResult, fieldsByID map[int]QuestionField, verifyByID map[int]FilledField) string {
	seen := map[int]bool{}
	for _, r := range v.Results {
		if seen[r.ID] {
			return "each field id may appear only once in results"
		}
		seen[r.ID] = true
	}
	for _, r := range v.Results {
		if _, ok := fieldsByID[r.ID]; !ok {
			return fmt.Sprintf("unknown field id %d", r.ID)
		}
	}
	seen = map[int]bool{}
	for _, c := range v.Corrections {
		if seen[c.ID] {
			return "each verify id may appear only once in corrections"
		}
		seen[c.ID] = true
	}
	for _, c := range v.Corrections {
		if _, ok := verifyByID[c.ID]; !ok {
			return fmt.Sprintf("unknown verify id %d", c.ID)
		}
	}
	return ""
}

// keepFitting keeps the answers that fit their field: within maxLength, and
// for option fields one of the options (matched ignoring case and spacing,
// returned exactly as shown). An answer that doesn't fit is dropped, so that
// field stays with the person and the good answers still arrive.
func keepFitting(v AnswerQuestionsResult, fieldsByID map[int]QuestionField, verifyByID map[int]FilledField) AnswerQuestionsResult {
	out := AnswerQuestionsResult{Results: make([]Answer, len(v.Results)), Corrections: []Correction{}}
	for i, r := range v.Results {
		out.Results[i] = Answer{ID: r.ID}
		if f, ok := fieldsByID[r.ID]; ok && r.Value != nil {
			out.Results[i].Value = fitting(*r.Value, f.Options, f.MaxLength)
		}
	}
	for _, c := range v.Corrections {
		if f, ok := verifyByID[c.ID]; ok {
			if value := fitting(c.Value, f.Options, f.MaxLength); value != nil {
				out.Corrections = append(out.Corrections, Correction{ID: c.ID, Value: *value})
			}
		}
	}
	return out
}

// fitting is the value as it goes into the field, or nil when it can't go in
// (a blank never clears a field).
func fitting(value string, options []string, maxLength int) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	if len(options) > 0 {
		for _, o := range options {
			if looseKey(o) == looseKey(value) {
				return &o
			}
		}
		return nil
	}
	if maxLength > 0 && textLength(value) > maxLength {
		return nil
	}
	return &value
}
