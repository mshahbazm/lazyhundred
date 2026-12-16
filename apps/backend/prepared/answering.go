package prepared

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/rate"
	"go.laravel.com/web"

	"app/agents"
	"app/ai/generate"
	"app/ai/tasks"
	"app/api"
	"app/apply"
	"app/limits"
	"app/models"
	"app/plans"
	"app/services"
	"app/writing"
)

// Our AI answers what a prepared application's form leaves blank once the
// profile and the answer bank have filled what they know (Prefill), and
// writes the cover letter when the form asks for one and none was given.
// It runs as a queued job, once per form read (ai_asked_at), and fills only
// what is still blank when it lands: answers someone gave (the person's AI,
// the person) are never overwritten, demographic questions and files are
// never answered, and an option answer must be one of the options exactly.
// Without an AI key nothing is asked and the blanks stay for the person.

// AnswerCap is how many applications our AI answers per person per day.
var AnswerCap = limits.Daily{Bucket: "ai.prepare", Free: plans.All[plans.Free].DailyPreparations, Paid: plans.All[plans.Pro].DailyPreparations}

// agentGrace is how long our AI waits after the person's AI app read a
// form: the app usually answers it at once (save_answers), and we only
// fill what it left.
const agentGrace = 10 * time.Minute

// Answering is the queued job that answers one prepared application's blanks.
type Answering struct {
	ID     uuid.UUID `json:"id"`
	UserID uuid.UUID `json:"userId"`
}

func (Answering) JobOptions() queue.Options {
	return queue.Options{Tries: 1}
}

func (j Answering) Handle(ctx context.Context) error {
	err := answerBlanks(ctx, j.UserID, j.ID)
	if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
		return nil // today's answers are spent: the blanks stay for the person
	}
	if errors.Is(err, generate.ErrFailed) || errors.Is(err, generate.ErrUnavailable) || errors.Is(err, tasks.ErrInvalid) {
		slog.InfoContext(ctx, "prepared application not answered by AI", "prepared", j.ID, "error", err)
		return nil
	}
	return err
}

// askAI queues our AI for a row whose form was (re)read, at most once per
// read: a later read of the same form asks nothing. After the person's AI
// app read it, our AI waits agentGrace so the app answers first.
func askAI(ctx context.Context, row models.PreparedApplication) error {
	if services.From(ctx).AI == nil || !isIn(row.Status, editable) {
		return nil
	}
	if len(blanks(row)) == 0 && (!wantsLetter(row) || writing.CoverLetterCap.LimitFor(ctx, models.CurrentUser(ctx)) == 0) {
		return nil
	}
	claimed, err := db.Select[uuid.UUID](ctx, `
		update app.prepared_applications set ai_asked_at = now()
		where id = ? and (ai_asked_at is null or ai_asked_at < coalesce(form_read_at, created_at)) returning id`, row.ID)
	if err != nil || len(claimed) == 0 {
		return err
	}
	dispatch := queue.Delay(0)
	if agents.Is(ctx) {
		dispatch = queue.Delay(agentGrace)
	}
	_, err = dispatch.Dispatch(ctx, Answering{ID: row.ID, UserID: row.UserID})
	return err
}

// askAILater is askAI from a request that must not fail for it: the form
// is saved either way, and a lost ask only leaves the blanks to the person.
func askAILater(ctx context.Context, row models.PreparedApplication) {
	if err := askAI(ctx, row); err != nil {
		slog.ErrorContext(ctx, "asking AI for a prepared application failed", "prepared", row.ID, "error", err)
	}
}

// blanks are the questions our AI may answer: unanswered, not demographic,
// not a file, not the cover letter (written apart, into cover_letter).
func blanks(row models.PreparedApplication) []apply.Question {
	answered := map[string]bool{}
	for _, a := range row.Answers.V {
		if !a.Value.IsBlank() {
			answered[a.QuestionID] = true
		}
	}
	var out []apply.Question
	for _, q := range row.Questions.V {
		if !answered[q.ID] && aiMayAnswer(q) {
			out = append(out, q)
		}
	}
	return out
}

// aiMayAnswer: a question our AI may answer. Never one left to the page
// (files, captchas), a demographic one, or the cover-letter question itself.
func aiMayAnswer(q apply.Question) bool {
	// Some sites put the actual question in the description and use a
	// generic label. Never turn that into an unmetered letter draft.
	return !apply.IsLeftToPage(q) && !apply.IsDemographic(q.Label) && !apply.IsCoverLetter(q) && !apply.IsDirect(q) &&
		(q.Description == nil || !apply.CoverLetterFile.MatchString(*q.Description))
}

// wantsLetter: the form asks for a cover letter and none was given.
func wantsLetter(row models.PreparedApplication) bool {
	if row.CoverLetter != nil && strings.TrimSpace(*row.CoverLetter) != "" {
		return false
	}
	for _, q := range row.Questions.V {
		if !apply.TakesLetter(q) && !(q.Type == "file" && apply.IsCoverLetter(q)) {
			continue
		}
		for _, a := range row.Answers.V {
			if a.QuestionID == q.ID && !a.Value.IsBlank() {
				return false
			}
		}
		return true
	}
	return false
}

// answerBlanks asks our AI, then merges what it wrote into the row under
// its lock, filling only what is still blank then.
func answerBlanks(ctx context.Context, userID, id uuid.UUID) error {
	g, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		return err
	}
	row, err := ownRow(ctx, userID, id)
	if coded, ok := errors.AsType[*api.Error](err); ok && coded.Code == api.NotFound {
		return nil // removed from the queue meanwhile
	}
	if err != nil {
		return err
	}
	questions, letter := blanks(row), wantsLetter(row)
	if !isIn(row.Status, editable) || len(questions) == 0 && !letter {
		return nil
	}
	if err := AnswerCap.Take(ctx, userID); err != nil {
		return err
	}
	job, err := writing.LoadJob(ctx, row.JobID)
	if _, gone := errors.AsType[*web.InputError](err); gone {
		return nil // the job left the directory meanwhile
	}
	if err != nil {
		return err
	}
	facts, err := writing.LoadFacts(ctx, userID, append(job.Pages, row.URL))
	if err != nil || facts.Empty() {
		return err
	}
	caller := generate.ForUser(userID.String(), map[string]any{"for": "prepared", "jobId": row.JobID.String()})

	// The model sees numbers, not the ATS's field names.
	fields := make([]tasks.QuestionField, len(questions))
	for i, q := range questions {
		fields[i] = questionField(i, q)
	}
	var answers []apply.Answer
	if len(fields) > 0 {
		result, err := tasks.AnswerQuestions(ctx, g, caller, facts.Profile, tasks.AnswerQuestionsRequest{
			Fields: fields, Verify: []tasks.FilledField{}, SavedAnswers: facts.Saved, JobContext: job.Text,
		})
		if err != nil {
			return err
		}
		for _, r := range result.Results {
			if r.Value == nil || r.ID < 0 || r.ID >= len(questions) {
				continue
			}
			// The same check as an answer from the person's AI: options exactly, lengths, shapes.
			if value, problem := checkAnswer(questions[r.ID], fitList(questions[r.ID], *r.Value)); problem == "" {
				answers = append(answers, apply.Answer{QuestionID: questions[r.ID].ID, Value: value, Source: apply.ByAI})
			}
		}
	}
	var coverLetter string
	if letter && facts.Profile != nil {
		// The same quota covers direct drafts, page answers and queued jobs.
		// If spent (or downgraded), keep the other answers.
		allowed, err := writing.SpendLetter(ctx, userID)
		if err != nil {
			return err
		}
		if allowed {
			coverLetter, err = tasks.WriteCoverLetter(ctx, g, caller, *facts.Profile, job.Text)
		}
		if errors.Is(err, generate.ErrFailed) {
			// No acceptable letter: the answers still go in, the letter stays for the person.
			slog.InfoContext(ctx, "cover letter not written by AI", "prepared", id)
			coverLetter, err = "", nil
		}
		if err != nil {
			return err
		}
	}
	if len(answers) == 0 && coverLetter == "" {
		return nil
	}
	return mergeAI(ctx, userID, id, answers, coverLetter)
}

// questionField is a question as the model reads it: the description goes
// with the label (it often says what the question really asks).
func questionField(i int, q apply.Question) tasks.QuestionField {
	label := q.Label
	if q.Description != nil && *q.Description != "" {
		label += "\n" + *q.Description
	}
	f := tasks.QuestionField{ID: i, Question: label, Kind: q.Type, Required: q.Required}
	for _, o := range q.Options {
		f.Options = append(f.Options, o.Label)
	}
	if q.MaxLength != nil {
		f.MaxLength = *q.MaxLength
	}
	return f
}

// fitList reads a multiselect's answer (the model gives one text) as its
// list of options; any other question's answer is the text itself.
func fitList(q apply.Question, text string) apply.Value {
	if q.Type != "multiselect" {
		return apply.TextValue(text)
	}
	if value, ok := apply.FitValue(q, text); ok {
		return value
	}
	return apply.ListValue([]string{text})
}

// mergeAI adds our AI's answers and letter to the row as it is now, under
// its lock: a question answered meanwhile (by anyone) keeps that answer, a
// letter given meanwhile stays, and a row that moved on is left alone.
func mergeAI(ctx context.Context, userID, id uuid.UUID, given []apply.Answer, letter string) error {
	resumes, err := loadResumes(ctx, userID)
	if err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		row, err := lockRow(ctx, userID, "id", id)
		if err != nil || row == nil || !isIn(row.Status, editable) {
			return err
		}
		current := map[string]apply.Question{}
		for _, q := range row.Questions.V {
			current[q.ID] = q
		}
		merged := []apply.Answer{}
		answered := map[string]bool{}
		for _, a := range row.Answers.V {
			merged = append(merged, a)
			if !a.Value.IsBlank() {
				answered[a.QuestionID] = true
			}
		}
		added := 0
		for _, a := range given {
			// Still a question on the form, still blank, and still a fit for it as it
			// is now: a read or capture during the call may have changed its options or flags.
			q, ok := current[a.QuestionID]
			if !ok || answered[a.QuestionID] || !aiMayAnswer(q) {
				continue
			}
			value, problem := checkAnswer(q, a.Value)
			if problem != "" {
				continue
			}
			a.Value = value
			merged = append(withoutAnswer(merged, a.QuestionID), a)
			answered[a.QuestionID] = true
			added++
		}
		addLetter := letter != "" && wantsLetter(*row)
		if !addLetter && added == 0 {
			return nil
		}
		if addLetter {
			row.CoverLetter = &letter
		}
		sets := `answers = ?, gaps = ?, updated_at = now()`
		args := []any{db.NewJSON(merged), apply.CountGaps(row.Questions.V, merged, len(resumes) > 0, row.CoverLetter)}
		if addLetter {
			sets += `, cover_letter = ?`
			args = append(args, letter)
		}
		if row.PreparedBy == nil {
			sets += `, prepared_by = 'ai'`
		}
		_, err = updateRow(ctx, row.ID, sets, args...)
		slog.InfoContext(ctx, "prepared application answered by AI", "prepared", id, "answers", added, "letter", addLetter)
		return err
	})
}

func withoutAnswer(answers []apply.Answer, questionID string) []apply.Answer {
	out := answers[:0:0]
	for _, a := range answers {
		if a.QuestionID != questionID {
			out = append(out, a)
		}
	}
	return out
}
