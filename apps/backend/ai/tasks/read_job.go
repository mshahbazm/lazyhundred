package tasks

// "What does this job actually want?" Reads a posting into its role and
// requirements: the first step of rating requirements and tailoring a CV.

import (
	"context"
	"fmt"
	"strings"

	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

const (
	// readJobMaxChars cuts long postings: the requirements are near the top.
	readJobMaxChars = 24_000
	// readJobMaxOutputTokens: a handful of short lists, plus room for the model's reasoning.
	readJobMaxOutputTokens = 4_000
)

// JobRequirements is what a posting asks for.
type JobRequirements struct {
	Role        string   `json:"role"`
	Seniority   string   `json:"seniority"`
	Company     string   `json:"company"`
	MustHaves   []string `json:"mustHaves"`
	NiceToHaves []string `json:"niceToHaves"`
	Keywords    []string `json:"keywords"`
	Tone        string   `json:"tone"`
}

var jobRequirementsSchema = schema.Object(
	schema.Field("role", schema.String()),
	schema.Field("seniority", schema.String()),
	schema.Field("company", schema.String()),
	schema.Field("mustHaves", schema.Array(schema.String())),
	schema.Field("niceToHaves", schema.Array(schema.String())),
	schema.Field("keywords", schema.Array(schema.String()).Describe("ATS keywords worth reflecting")),
	schema.Field("tone", schema.String().Describe("e.g. startup-casual, enterprise-formal")),
)

func ReadJob(ctx context.Context, g generate.Generator, caller *generate.Caller, jobText string) (JobRequirements, error) {
	if strings.TrimSpace(jobText) == "" {
		return JobRequirements{}, fmt.Errorf("%w: the job posting has no text", ErrInvalid)
	}
	input, err := inputJSON(struct {
		JobPosting string `json:"jobPosting"`
	}{clip(jobText, readJobMaxChars)})
	if err != nil {
		return JobRequirements{}, err
	}
	return generate.Generate(ctx, g, caller, generate.Call[JobRequirements]{
		Prompt: prompts.ReadJob,
		Input:  input,
		Output: jobRequirementsSchema,
		// Some postings list no hard requirements; only the role is required.
		Check: func(j JobRequirements) string {
			if strings.TrimSpace(j.Role) == "" {
				return "Missing role."
			}
			return ""
		},
		MaxOutputTokens: readJobMaxOutputTokens,
	})
}
