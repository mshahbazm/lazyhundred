package writing

import (
	"context"
	"errors"
	"uuid"

	"go.laravel.com/rate"

	"app/ai/generate"
	"app/ai/tasks"
	"app/api"
	"app/limits"
	"app/plans"
	"app/services"
)

// CoverLetterCap is shared by the API and the dashboard plan summary.
var CoverLetterCap = limits.Daily{Bucket: "ai.cover_letter", Free: plans.All[plans.Free].DailyLetters, Paid: plans.All[plans.Pro].DailyLetters}

// SpendLetter is for forms. A plan without drafts or an exhausted daily
// allowance leaves the letter blank without blocking the other answers.
func SpendLetter(ctx context.Context, userID uuid.UUID) (bool, error) {
	err := CoverLetterCap.Take(ctx, userID)
	if denied, ok := errors.AsType[*api.Error](err); ok && denied.Code == api.Forbidden {
		return false, nil
	}
	if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return false, nil
	}
	return err == nil, err
}

// CoverLetterInput is the job a letter is for: a directory job, a job
// page's text, or neither for a general letter.
type CoverLetterInput struct {
	JobID   *uuid.UUID
	JobText string
}

// CoverLetter writes a letter for the person to edit (never saved here):
// for one job, or a general one; it adapts their saved letter when they
// have one. Without our AI: AI_UNAVAILABLE; with nothing to write from,
// VALIDATION_FAILED on profile.
func CoverLetter(ctx context.Context, userID uuid.UUID, in CoverLetterInput) (string, error) {
	g, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		return "", err
	}
	jobText := in.JobText
	meta := map[string]any{"for": "cover_letter"}
	if in.JobID != nil {
		job, err := LoadJob(ctx, *in.JobID)
		if err != nil {
			return "", err
		}
		jobText = job.Text
		meta["jobId"] = in.JobID.String()
	}
	facts, err := LoadFacts(ctx, userID, nil)
	if err != nil {
		return "", err
	}
	if facts.Profile == nil || (Facts{Profile: facts.Profile}).Empty() {
		return "", api.Invalid("profile", "Fill in your profile first: a letter is written from it")
	}
	return tasks.WriteCoverLetter(ctx, g, generate.ForUser(userID.String(), meta), *facts.Profile, jobText)
}
