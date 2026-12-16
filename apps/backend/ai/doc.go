// Package ai is our own model calls: the person's data the prompts read, and
// the views of it each kind of prompt may see. How the pieces fit:
//
//	ai/prompts    the words: one Prompt per purpose, versioned; shared text in shared.go
//	ai/schema     the shape of an answer: the strict JSON schema sent, and the check of what came back
//	ai/tasks      the named, typed helpers features call (RateRelevance, TailorCV, …): each builds
//	              its input, names its prompt and output schema, and checks our rules. Live
//	              behind a route: ReadResume (resumes), RateRelevance, ReadJob and
//	              RateRequirements (fit), ClassifyCompany (the enricher)
//	ai/generate   the ONE place that calls a model; records every attempt through a Recorder
//
// This package (ai) holds the inputs the tasks read (Profile, TailoredResume,
// Industries) and the profile views (views.go). These are local on purpose:
// at merge they can be swapped for the app's shared domain types.
package ai
