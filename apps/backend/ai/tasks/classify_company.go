package tasks

// "What does this company do?" One cheap call per company, from its homepage
// description and its open jobs: an industry from our fixed list
// (ai.Industries) and whether it is an agency or staffing firm. Run by the
// enricher in the background, on no one's behalf.

import (
	"context"

	"app/ai"
	"app/ai/generate"
	"app/ai/prompts"
	"app/ai/schema"
)

// classifyCompanyMaxOutputTokens: two short fields, plus room for a reasoning model's thinking.
const classifyCompanyMaxOutputTokens = 2_000

// CompanyClass is the answer: nil when the data doesn't say enough.
type CompanyClass struct {
	Industry *string `json:"industry"`
	// Kind is "direct", "agency" or "staffing".
	Kind *string `json:"kind"`
}

type CompanyClassInput struct {
	Name    string  `json:"name"`
	Website *string `json:"website"`
	// Description is the homepage's own description.
	Description *string `json:"description"`
	// JobTitles are titles of its open jobs (a sample).
	JobTitles []string `json:"jobTitles"`
	// AboutFromJobs is what its jobs say about the company (their "about us" parts), short.
	AboutFromJobs []string `json:"aboutFromJobs"`
}

// The enums are the check: the answer is one of our industries or null.
var companyClassSchema = schema.Object(
	schema.Field("industry", schema.Enum(ai.Industries...).Nullable()),
	schema.Field("kind", schema.Enum("direct", "agency", "staffing").Nullable()),
)

// ClassifyCompany asks our AI what the company does.
func ClassifyCompany(ctx context.Context, g generate.Generator, caller *generate.Caller, in CompanyClassInput) (CompanyClass, error) {
	in.JobTitles = orEmpty(in.JobTitles)
	in.AboutFromJobs = orEmpty(in.AboutFromJobs)
	input, err := inputJSON(in)
	if err != nil {
		return CompanyClass{}, err
	}
	return generate.Generate(ctx, g, caller, generate.Call[CompanyClass]{
		Prompt:          prompts.ClassifyCompany,
		Input:           input,
		Output:          companyClassSchema,
		MaxOutputTokens: classifyCompanyMaxOutputTokens,
	})
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
