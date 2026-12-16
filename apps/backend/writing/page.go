package writing

import (
	"context"
	"slices"
	"uuid"

	"app/ai/generate"
	"app/ai/tasks"
	"app/apply"
	"app/profile"
	"app/services"
)

// Limits of one page's request: the extension sends at most this many
// unanswered fields, and as many filled ones to check, in one call.
const (
	PageMaxFields    = 40
	PageMaxTextChars = 20_000
)

// PageInput is a form the person has open: the fields nothing we know
// filled, the filled ones to check, and the job (a directory job, or the
// page's address and text).
type PageInput struct {
	Fields []tasks.QuestionField
	Verify []tasks.FilledField
	// JobID is the directory job when the page is one we know; else the
	// page's own address and text stand for it.
	JobID    *uuid.UUID
	PageURL  string
	PageText string
}

// AnswerPage answers what it can of a page's form, and corrects filled
// values that are demonstrably wrong. Without our AI: AI_UNAVAILABLE. An
// answer the facts can't give comes back null; one that doesn't fit its
// field (an option not offered, over its length) is dropped.
func AnswerPage(ctx context.Context, userID uuid.UUID, in PageInput) (tasks.AnswerQuestionsResult, error) {
	directAnswers := tasks.AnswerQuestionsResult{Results: []tasks.Answer{}, Corrections: []tasks.Correction{}}
	// Never rewrite a person's own letter, pay expectations or LinkedIn URL.
	in.Verify = slices.DeleteFunc(in.Verify, func(f tasks.FilledField) bool {
		return apply.CoverLetterFile.MatchString(f.Question) || apply.IsDirect(apply.Question{Label: f.Question})
	})
	if len(in.Fields)+len(in.Verify) == 0 {
		return directAnswers, nil
	}
	jobText, pages := in.PageText, []string{in.PageURL}
	meta := map[string]any{"for": "page"}
	if in.JobID != nil {
		job, err := LoadJob(ctx, *in.JobID)
		if err != nil {
			return directAnswers, err
		}
		jobText, pages = job.Text, append(job.Pages, in.PageURL)
		meta["jobId"] = in.JobID.String()
	}
	facts, err := LoadFacts(ctx, userID, pages)
	if err != nil {
		return directAnswers, err
	}
	// Older clients may send known fields here. Handle them deterministically,
	// including when the person's only saved facts are their pay or LinkedIn.
	var saved *profile.Profile
	if p := facts.Profile; p != nil {
		saved = &profile.Profile{}
		saved.Links.LinkedIn = p.Links.LinkedIn
		saved.Facts.SalaryMonthly, saved.Facts.SalaryHourly = p.Facts.SalaryMonthly, p.Facts.SalaryHourly
		saved.Facts.SalaryCurrency = p.Facts.SalaryCurrency
	}
	in.Fields = slices.DeleteFunc(in.Fields, func(f tasks.QuestionField) bool {
		q := apply.Question{Label: f.Question, Type: f.Kind}
		if f.MaxLength > 0 {
			q.MaxLength = &f.MaxLength
		}
		value, direct := apply.DirectValue(q, saved)
		if direct && value != "" && len(f.Options) == 0 {
			directAnswers.Results = append(directAnswers.Results, tasks.Answer{ID: f.ID, Value: &value})
		}
		return direct
	})
	if facts.Empty() || len(in.Fields)+len(in.Verify) == 0 {
		return directAnswers, nil
	}
	g, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		if len(directAnswers.Results) > 0 {
			return directAnswers, nil
		}
		return directAnswers, err
	}
	// One draft per application. Repeated letter fields must not let one
	// request generate multiple letters on one allowance.
	var letter *tasks.QuestionField
	in.Fields = slices.DeleteFunc(in.Fields, func(f tasks.QuestionField) bool {
		if !apply.CoverLetterFile.MatchString(f.Question) {
			return false
		}
		if letter == nil && apply.TakesLetter(apply.Question{Type: f.Kind, Label: f.Question}) {
			letter = &f
		}
		return true
	})
	if letter != nil && facts.Profile != nil {
		allowed, err := SpendLetter(ctx, userID)
		if err != nil {
			return directAnswers, err
		}
		if allowed {
			in.Fields = append(in.Fields, *letter)
		}
	}
	if len(in.Fields)+len(in.Verify) == 0 {
		return directAnswers, nil
	}
	result, err := tasks.AnswerQuestions(ctx, g, generate.ForUser(userID.String(), meta), facts.Profile, tasks.AnswerQuestionsRequest{
		Fields: in.Fields, Verify: in.Verify, SavedAnswers: facts.Saved, JobContext: jobText,
	})
	result.Results = append(result.Results, directAnswers.Results...)
	return result, err
}
