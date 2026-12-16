package tasks

// "How well do I fit this job?" The full rubric, honest rather than
// encouraging: read the job, then cite, classify and score every requirement
// against the anonymized profile. The prompt asks for the ceilings; the code
// enforces them.

import (
	"context"
	"fmt"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// rateRequirementsMaxOutputTokens: one scored entry per requirement with quotes, plus room for reasoning.
	rateRequirementsMaxOutputTokens = 12_000
	// several missing must-haves cap the overall score.
	several = 2
)

type Criterion struct {
	Requirement    string   `json:"requirement"`
	MustHave       bool     `json:"mustHave"`
	Relevance      string   `json:"relevance"`
	Score          int      `json:"score"`
	EvidenceQuotes []string `json:"evidenceQuotes"`
	Commentary     string   `json:"commentary"`
	NotObserved    bool     `json:"notObserved"`
}

type RequirementsRating struct {
	OverallScore int         `json:"overallScore"`
	Verdict      string      `json:"verdict"`
	Criteria     []Criterion `json:"criteria"`
	Gaps         []string    `json:"gaps"`
	Strengths    []string    `json:"strengths"`
}

type RequirementsResult struct {
	Job    JobRequirements    `json:"job"`
	Rating RequirementsRating `json:"rating"`
}

var requirementsRatingSchema = schema.Object(
	schema.Field("overallScore", schema.Integer().Min(1).Max(10)),
	schema.Field("verdict", schema.String().Describe("one honest sentence: should they apply, and with what angle")),
	schema.Field("criteria", schema.Array(schema.Object(
		schema.Field("requirement", schema.String()),
		schema.Field("mustHave", schema.Boolean().Describe("true when the requirement is one of the job's mustHaves, false for a niceToHave")),
		schema.Field("relevance", schema.Enum("direct", "transferable", "unrelated")),
		// Unrelated evidence is capped at 3, by the prompt and again in code.
		schema.Field("score", schema.Integer().Min(1).Max(5)),
		schema.Field("evidenceQuotes", schema.Array(schema.String()).Describe("Verbatim from the profile; empty when notObserved")),
		schema.Field("commentary", schema.String()),
		schema.Field("notObserved", schema.Boolean().Describe("The profile simply doesn't address this requirement (not the same as scoring 1)")),
	))),
	schema.Field("gaps", schema.Array(schema.String())),
	schema.Field("strengths", schema.Array(schema.String()).MaxItems(3)),
)

func RateRequirements(ctx context.Context, g generate.Generator, caller *generate.Caller, profile ai.Profile, jobText string) (RequirementsResult, error) {
	if len(profile.Work) == 0 {
		return RequirementsResult{}, fmt.Errorf("%w: the profile has no work experience to rate", ErrInvalid)
	}
	job, err := ReadJob(ctx, g, caller, jobText)
	if err != nil {
		return RequirementsResult{}, err
	}
	type jobView struct {
		Role        string   `json:"role"`
		Seniority   string   `json:"seniority"`
		MustHaves   []string `json:"mustHaves"`
		NiceToHaves []string `json:"niceToHaves"`
	}
	input, err := inputJSON(struct {
		Job       jobView              `json:"job"`
		Candidate ai.AnonymizedProfile `json:"candidate"`
	}{jobView{job.Role, job.Seniority, job.MustHaves, job.NiceToHaves}, ai.Anonymized(profile)})
	if err != nil {
		return RequirementsResult{}, err
	}
	rating, err := generate.Generate(ctx, g, caller, generate.Call[RequirementsRating]{
		Prompt: prompts.RateRequirements,
		Input:  input,
		Output: requirementsRatingSchema,
		Check: func(r RequirementsRating) string {
			if len(r.Criteria) == 0 {
				return "criteria must not be empty."
			}
			return ""
		},
		MaxOutputTokens: rateRequirementsMaxOutputTokens,
	})
	if err != nil {
		return RequirementsResult{}, err
	}
	return RequirementsResult{Job: job, Rating: enforceCeilings(rating)}, nil
}

// enforceCeilings applies the rubric's rules the schema can't express
// (ranges are already enforced by the schema).
func enforceCeilings(r RequirementsRating) RequirementsRating {
	missingMustHaves := 0
	criteria := make([]Criterion, len(r.Criteria))
	for i, c := range r.Criteria {
		if c.Relevance == "unrelated" && c.Score > 3 {
			c.Score = 3
		}
		if c.NotObserved {
			c.Score = 1
			// Nothing observed means nothing to quote.
			c.EvidenceQuotes = []string{}
			if c.MustHave {
				missingMustHaves++
			}
		}
		criteria[i] = c
	}
	r.Criteria = criteria
	// Several must-haves the profile doesn't show cap the overall score at 5.
	if missingMustHaves >= several {
		r.OverallScore = min(r.OverallScore, 5)
	}
	return r
}
