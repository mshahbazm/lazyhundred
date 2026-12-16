package tasks

// An editable cover letter for one job (its posting as jobContext) or a
// general one (no jobContext), nothing invented. When the person saved a
// letter, it is lightly edited rather than replaced.

import (
	"context"
	"strings"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

// writeCoverLetterMaxOutputTokens: two or three paragraphs, plus room for reasoning.
const writeCoverLetterMaxOutputTokens = 4_000

type coverLetter struct {
	Letter *string `json:"letter"`
}

var coverLetterSchema = schema.Object(
	schema.Field("letter", schema.String().Nullable().Describe("null only when the saved letter and the profile conflict on a fact the letter needs")),
)

// WriteCoverLetter writes the letter; jobContext is the job posting's text
// ("" for a general letter), employer and role details only.
func WriteCoverLetter(ctx context.Context, g generate.Generator, caller *generate.Caller, profile ai.Profile, jobContext string) (string, error) {
	writingReference := strings.TrimSpace(profile.CoverLetter)
	prompt := prompts.WriteCoverLetter
	if writingReference != "" {
		prompt = prompts.AdaptCoverLetter
	}
	input, err := inputJSON(struct {
		WritingReference string             `json:"writingReference,omitempty"`
		JobContext       string             `json:"jobContext"`
		Profile          ai.ApplyingProfile `json:"profile"`
	}{clip(writingReference, maxLetterChars), clip(strings.TrimSpace(jobContext), jobContextMaxChars), ai.ForApplying(profile)})
	if err != nil {
		return "", err
	}
	v, err := generate.Generate(ctx, g, caller, generate.Call[coverLetter]{
		Prompt: prompt,
		Input:  input,
		Output: coverLetterSchema,
		// Null is allowed only when there is a saved letter to fall back on.
		Check: func(v coverLetter) string {
			switch {
			case v.Letter == nil && writingReference == "":
				return "letter must not be null."
			case v.Letter != nil && strings.TrimSpace(*v.Letter) == "":
				return "letter must not be empty."
			}
			return ""
		},
		MaxOutputTokens: writeCoverLetterMaxOutputTokens,
	})
	if err != nil {
		return "", err
	}
	// Sources in conflict: the person's own saved letter, unchanged, is the safe answer.
	if v.Letter != nil && strings.TrimSpace(*v.Letter) != "" {
		return strings.TrimSpace(*v.Letter), nil
	}
	return writingReference, nil
}
