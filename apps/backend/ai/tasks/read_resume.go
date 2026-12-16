package tasks

// "What does this CV say?" Reads an uploaded CV's text into profile facts.
// The caller adds only what the profile doesn't have yet (resumes.Read):
// nothing on the profile is ever replaced by what a model read.

import (
	"context"
	"fmt"
	"strings"

	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// readResumeMaxChars: a long CV is still a few pages.
	readResumeMaxChars = 40_000
	// readResumeMaxOutputTokens: a whole CV as facts, plus room for reasoning.
	readResumeMaxOutputTokens = 16_000
)

// ResumeReading is what a CV says.
type ResumeReading struct {
	IsResume   bool     `json:"isResume"`
	Headline   string   `json:"headline"`
	Summary    string   `json:"summary"`
	Industries []string `json:"industries"`
	Skills     []string `json:"skills"`
	Work       []struct {
		Company    string   `json:"company"`
		Title      string   `json:"title"`
		Location   string   `json:"location"`
		StartMonth *int     `json:"startMonth"`
		StartYear  *int     `json:"startYear"`
		EndMonth   *int     `json:"endMonth"`
		EndYear    *int     `json:"endYear"`
		IsCurrent  bool     `json:"isCurrent"`
		Skills     []string `json:"skills"`
		Highlights []string `json:"highlights"`
	} `json:"work"`
	Education []struct {
		School       string `json:"school"`
		Degree       string `json:"degree"`
		FieldOfStudy string `json:"fieldOfStudy"`
		StartYear    *int   `json:"startYear"`
		EndYear      *int   `json:"endYear"`
	} `json:"education"`
	Languages []struct {
		LangCode    string `json:"langCode"`
		Name        string `json:"name"`
		Proficiency string `json:"proficiency"`
	} `json:"languages"`
	Certifications []struct {
		Name                string `json:"name"`
		IssuingOrganization string `json:"issuingOrganization"`
		Year                *int   `json:"year"`
	} `json:"certifications"`
	Links struct {
		Website   string `json:"website"`
		GitHub    string `json:"github"`
		LinkedIn  string `json:"linkedin"`
		Portfolio string `json:"portfolio"`
		Other     string `json:"other"`
	} `json:"links"`
}

var (
	month = schema.Integer().Min(1).Max(12).Nullable()
	year  = schema.Integer().Min(1900).Max(2100).Nullable()

	resumeReadingSchema = schema.Object(
		schema.Field("isResume", schema.Boolean()),
		schema.Field("headline", schema.String()),
		schema.Field("summary", schema.String()),
		schema.Field("industries", schema.Array(schema.String()).MaxItems(5)),
		schema.Field("skills", schema.Array(schema.String())),
		schema.Field("work", schema.Array(schema.Object(
			schema.Field("company", schema.String()),
			schema.Field("title", schema.String()),
			schema.Field("location", schema.String()),
			schema.Field("startMonth", month),
			schema.Field("startYear", year),
			schema.Field("endMonth", month),
			schema.Field("endYear", year),
			schema.Field("isCurrent", schema.Boolean()),
			schema.Field("skills", schema.Array(schema.String())),
			schema.Field("highlights", schema.Array(schema.String())),
		))),
		schema.Field("education", schema.Array(schema.Object(
			schema.Field("school", schema.String()),
			schema.Field("degree", schema.String()),
			schema.Field("fieldOfStudy", schema.String()),
			schema.Field("startYear", year),
			schema.Field("endYear", year),
		))),
		schema.Field("languages", schema.Array(schema.Object(
			schema.Field("langCode", schema.String().Describe("2-letter ISO 639-1")),
			schema.Field("name", schema.String()),
			schema.Field("proficiency", schema.Enum("elementary", "limited_working", "professional_working", "full_professional", "native_bilingual")),
		))),
		schema.Field("certifications", schema.Array(schema.Object(
			schema.Field("name", schema.String()),
			schema.Field("issuingOrganization", schema.String()),
			schema.Field("year", year),
		))),
		schema.Field("links", schema.Object(
			schema.Field("website", schema.String()),
			schema.Field("github", schema.String()),
			schema.Field("linkedin", schema.String()),
			schema.Field("portfolio", schema.String()),
			schema.Field("other", schema.String()),
		)),
	)
)

// ReadResume reads a CV's text. A text that isn't a CV is ErrInvalid.
func ReadResume(ctx context.Context, g generate.Generator, caller *generate.Caller, cvText string) (ResumeReading, error) {
	if strings.TrimSpace(cvText) == "" {
		return ResumeReading{}, fmt.Errorf("%w: the CV has no text", ErrInvalid)
	}
	input, err := inputJSON(struct {
		CV string `json:"cv"`
	}{clip(cvText, readResumeMaxChars)})
	if err != nil {
		return ResumeReading{}, err
	}
	reading, err := generate.Generate(ctx, g, caller, generate.Call[ResumeReading]{
		Prompt:          prompts.ReadResume,
		Input:           input,
		Output:          resumeReadingSchema,
		MaxOutputTokens: readResumeMaxOutputTokens,
	})
	if err != nil {
		return ResumeReading{}, err
	}
	if !reading.IsResume {
		return ResumeReading{}, fmt.Errorf("%w: the text is not a CV", ErrInvalid)
	}
	return reading, nil
}
