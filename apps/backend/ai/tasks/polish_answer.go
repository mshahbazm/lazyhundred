package tasks

// A saved answer as one clean sentence, the same facts and nothing more.
// The person's answer stays the truth: the polish is only ever kept beside
// it (answers.polished), and dropped when the answer changes.

import (
	"context"
	"strings"

	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// PolishMaxChars: longer answers are written with care already (or are
	// essays), and stay as the person wrote them.
	PolishMaxChars = 600
	// polishQuestionMaxChars cuts a long question: its gist is enough.
	polishQuestionMaxChars = 300
	// polishMaxOutputTokens: one sentence, plus room for reasoning.
	polishMaxOutputTokens = 1_000
)

type polished struct {
	Polished *string `json:"polished"`
}

var polishedSchema = schema.Object(
	schema.Field("polished", schema.String().Nullable().Describe("The answer as one first-person sentence, or null when it can't become one without adding facts")),
)

// PolishAnswer is answer as one clean sentence, or "" when there is nothing
// better (already a sentence, or the model had nothing acceptable). An
// answer of several lines or over PolishMaxChars is ErrInvalid.
func PolishAnswer(ctx context.Context, g generate.Generator, caller *generate.Caller, question, answer string) (string, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" || strings.Contains(answer, "\n") || textLength(answer) > PolishMaxChars {
		return "", ErrInvalid
	}
	input, err := inputJSON(struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	}{clip(strings.TrimSpace(question), polishQuestionMaxChars), answer})
	if err != nil {
		return "", err
	}
	// A polish that balloons is worse than the answer: it can only be adding.
	longest := max(160, 3*textLength(answer))
	v, err := generate.Generate(ctx, g, caller, generate.Call[polished]{
		Prompt: prompts.PolishAnswer,
		Input:  input,
		Output: polishedSchema,
		Check: func(v polished) string {
			switch {
			case v.Polished != nil && strings.TrimSpace(*v.Polished) == "":
				return "polished must not be empty: return null instead"
			case v.Polished != nil && strings.Contains(strings.TrimSpace(*v.Polished), "\n"):
				return "polished must be one sentence on one line"
			case v.Polished != nil && textLength(*v.Polished) > longest:
				return "polished is far longer than the answer: keep the same facts, add nothing"
			}
			return ""
		},
		MaxOutputTokens: polishMaxOutputTokens,
		Effort:          "low",
	})
	if err != nil {
		return "", err
	}
	if v.Polished == nil {
		return "", nil
	}
	out := strings.Trim(strings.TrimSpace(*v.Polished), `"'“”`)
	if out == answer {
		return "", nil
	}
	return out, nil
}
