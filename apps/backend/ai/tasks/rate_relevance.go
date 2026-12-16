package tasks

// "How relevant is this person to this job?" One criterion, one call: an
// honest 1-10 with a verdict, strengths and gaps.

import (
	"context"
	"fmt"
	"strings"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// rateRelevanceMaxChars cuts long postings: the requirements are near the top.
	rateRelevanceMaxChars = 16_000
	// rateRelevanceMaxOutputTokens: a verdict and a few short lists, plus room for reasoning.
	rateRelevanceMaxOutputTokens = 4_000
)

type Relevance struct {
	Score     int      `json:"score"`
	Verdict   string   `json:"verdict"`
	Strengths []string `json:"strengths"`
	Gaps      []string `json:"gaps"`
}

var relevanceSchema = schema.Object(
	schema.Field("score", schema.Integer().Min(1).Max(10)),
	schema.Field("verdict", schema.String()),
	schema.Field("strengths", schema.Array(schema.String()).MaxItems(3)),
	schema.Field("gaps", schema.Array(schema.String()).MaxItems(5)),
)

func RateRelevance(ctx context.Context, g generate.Generator, caller *generate.Caller, profile ai.Profile, jobText string) (Relevance, error) {
	if strings.TrimSpace(jobText) == "" {
		return Relevance{}, fmt.Errorf("%w: the job posting has no text", ErrInvalid)
	}
	if len(profile.Work) == 0 {
		return Relevance{}, fmt.Errorf("%w: the profile has no work experience to rate", ErrInvalid)
	}
	input, err := inputJSON(struct {
		JobPosting string               `json:"jobPosting"`
		Candidate  ai.AnonymizedProfile `json:"candidate"`
	}{clip(jobText, rateRelevanceMaxChars), ai.Anonymized(profile)})
	if err != nil {
		return Relevance{}, err
	}
	return generate.Generate(ctx, g, caller, generate.Call[Relevance]{
		Prompt: prompts.RateRelevance,
		Input:  input,
		Output: relevanceSchema,
		Check: func(r Relevance) string {
			if strings.TrimSpace(r.Verdict) == "" {
				return "verdict must not be empty."
			}
			return ""
		},
		MaxOutputTokens: rateRelevanceMaxOutputTokens,
	})
}
