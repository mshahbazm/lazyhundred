// Package answers is the answer bank: every application question the person
// has answered, one row per normalized question (per job, for questions
// answered per job, like "why this company?"), with every wording seen kept
// in phrasings. answer is exactly what the person wrote; polished (our AI's
// one-sentence version, polish.go, or the person's own) is dropped whenever
// the answer changes, so it never states other facts.
package answers

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/api"
	"app/models"
)

// Types are the kinds of answer.
var Types = []string{"text", "select", "boolean", "number"}

// Answer is a saved answer as clients see it (contracts/answers.ts).
type Answer struct {
	ID           uuid.UUID  `json:"id"`
	Question     string     `json:"question"`
	QuestionNorm string     `json:"questionNorm"`
	Phrasings    []string   `json:"phrasings"`
	Answer       string     `json:"answer"`
	Polished     *string    `json:"polished"`
	AnswerType   string     `json:"answerType"`
	TimesUsed    int32      `json:"timesUsed"`
	LastUsedAt   *time.Time `json:"lastUsedAt"`
	JobURLs      []string   `json:"jobUrls"`
	// ForJobURL is set when the answer is for one job page only; nil = any job.
	ForJobURL *string   `json:"forJobUrl"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func from(r models.Answer) Answer {
	a := Answer{
		ID: r.ID, Question: r.Question, QuestionNorm: r.QuestionNorm, Phrasings: orEmpty(r.Phrasings),
		Answer: r.Answer, Polished: r.Polished, AnswerType: r.AnswerType, TimesUsed: r.TimesUsed,
		LastUsedAt: r.LastUsedAt, JobURLs: orEmpty(r.JobUrls), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.ForJobURL != "" {
		a.ForJobURL = &r.ForJobURL
	}
	return a
}

func fromRows(rows []models.Answer) []Answer {
	out := make([]Answer, 0, len(rows))
	for _, r := range rows {
		out = append(out, from(r))
	}
	return out
}

// List is every answer, most recently used first (never-used ones last,
// newest edit first). withoutDemographic leaves out equal-opportunity
// questions: for the person's AI app, which never answers them.
func List(ctx context.Context, userID uuid.UUID, withoutDemographic bool) ([]Answer, error) {
	rows, err := db.Select[models.Answer](ctx, `
		select * from app.answers where user_id = ?
		order by last_used_at desc nulls last, updated_at desc, id desc`, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Answer, 0, len(rows))
	for _, r := range rows {
		if withoutDemographic && IsDemographic(r.Question) {
			continue
		}
		out = append(out, from(r))
	}
	return out, nil
}

// Input is a question and its answer, saved by question.
type Input struct {
	Question string
	Answer   string
	// Polished is kept when SetPolished (nil clears it); else an existing
	// one is kept only while the answer is unchanged.
	Polished    *string
	SetPolished bool
	// AnswerType is "" for text on a new answer, and leaves an existing one's type alone.
	AnswerType string
	// ForJobURL is "" for an answer that fits any job.
	ForJobURL string
}

// Save saves by question (and job, for per-job answers): an existing answer
// to the same normalized question is updated, not duplicated, and a new
// wording joins its phrasings. One statement, so two saves at once can't race.
func Save(ctx context.Context, userID uuid.UUID, in Input) (Answer, error) {
	norm := NormalizeQuestion(in.Question)
	if norm == "" {
		return Answer{}, api.Invalid("question", "The question has no words")
	}
	answerType := in.AnswerType
	if answerType == "" {
		answerType = "text"
	}
	// polished: a value sent is kept; none sent keeps the old one only while the answer is unchanged.
	rows, err := db.Select[models.Answer](ctx, `
		insert into app.answers as a (user_id, question, question_norm, phrasings, answer, polished, answer_type, for_job_url)
		values (?, ?, ?, array[?::text], ?, ?, ?, ?)
		on conflict (user_id, question_norm, for_job_url) do update set
			question = excluded.question,
			answer = excluded.answer,
			polished = case when ?::boolean then excluded.polished when a.answer = excluded.answer then a.polished else null end,
			phrasings = case when excluded.question = any(a.phrasings) then a.phrasings else array_append(a.phrasings, excluded.question) end,
			answer_type = case when ?::boolean then excluded.answer_type else a.answer_type end,
			updated_at = now()
		returning *`,
		userID, in.Question, norm, in.Question, in.Answer, in.Polished, answerType, in.ForJobURL,
		in.SetPolished, in.AnswerType != "")
	if err != nil {
		return Answer{}, err
	}
	if in.SetPolished {
		return from(rows[0]), nil // the person wrote their own polish (or cleared it): ours isn't wanted
	}
	return from(rows[0]), queuePolishOf(ctx, rows[0])
}

// Change is an edit to a saved answer; nil fields stay as they are.
type Change struct {
	Answer *string
	// Polished: SetPolished says it was sent (nil clears it).
	Polished    *string
	SetPolished bool
	AnswerType  *string
}

// Update edits a saved answer. A changed answer drops an untouched polished
// version: it described the old answer.
func Update(ctx context.Context, userID, id uuid.UUID, c Change) (Answer, error) {
	rows, err := db.Select[models.Answer](ctx, `
		update app.answers set
			answer = coalesce(?, answer),
			polished = case when ?::boolean then ? when ?::text is null or answer = ? then polished else null end,
			answer_type = coalesce(?, answer_type),
			updated_at = case when ?::boolean then now() else updated_at end
		where id = ? and user_id = ?
		returning *`,
		c.Answer, c.SetPolished, c.Polished, c.Answer, c.Answer, c.AnswerType,
		c.Answer != nil || c.SetPolished || c.AnswerType != nil, id, userID)
	if err != nil {
		return Answer{}, err
	}
	if len(rows) == 0 {
		return Answer{}, api.Fail(api.NotFound, "Answer not found")
	}
	if c.Answer == nil || c.SetPolished {
		return from(rows[0]), nil // the answer wasn't written, or the person set the polish themselves
	}
	return from(rows[0]), queuePolishOf(ctx, rows[0])
}

// queuePolishOf queues a polish of a just-saved row (QueuePolish).
func queuePolishOf(ctx context.Context, r models.Answer) error {
	return QueuePolish(ctx, r.UserID, Polishable{ID: r.ID, Question: r.Question, Answer: r.Answer, AnswerType: r.AnswerType, Polished: r.Polished, PolishAskedFor: r.PolishAskedFor})
}

// Delete removes a saved answer.
func Delete(ctx context.Context, userID, id uuid.UUID) error {
	result, err := db.Exec(ctx, "delete from app.answers where id = ? and user_id = ?", id, userID)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n == 0 {
		return api.Fail(api.NotFound, "Answer not found")
	}
	return nil
}

// MarkUsed notes that the answer was filled into a form: one more use, now,
// on jobURL ("" when not known). One statement, so concurrent uses all count.
func MarkUsed(ctx context.Context, userID, id uuid.UUID, jobURL string) (Answer, error) {
	rows, err := db.Select[models.Answer](ctx, `
		update app.answers set
			times_used = times_used + 1,
			last_used_at = now(),
			updated_at = now(),
			job_urls = case when ? = '' or ? = any(job_urls) then job_urls else array_append(job_urls, ?::text) end
		where id = ? and user_id = ?
		returning *`,
		jobURL, jobURL, jobURL, id, userID)
	if err != nil {
		return Answer{}, err
	}
	if len(rows) == 0 {
		return Answer{}, api.Fail(api.NotFound, "Answer not found")
	}
	return from(rows[0]), nil
}

// RefuseDemographic fails for a demographic question: an AI app can't read
// or write the person's answers to those.
func RefuseDemographic(question string) error {
	if IsDemographic(question) {
		return api.Fail(api.Forbidden, "Demographic questions stay with the person: an AI app can't answer or change them")
	}
	return nil
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
