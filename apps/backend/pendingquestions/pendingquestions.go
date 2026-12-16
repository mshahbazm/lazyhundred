// Package pendingquestions is the application questions met while filling
// that have no answer yet. One per normalized question per person, with the
// answer bank's key (answers.NormalizeQuestion), so "Why us?" and "why us *"
// are one row. They wait until the person answers (the answer joins the
// bank) or dismisses them.
package pendingquestions

import (
	"context"
	"slices"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/answers"
	"app/api"
	"app/apply"
	"app/models"
	"app/pg"
	"app/profile"
)

// Question is a waiting question as clients see it (contracts/pending-questions.ts).
type Question struct {
	ID       uuid.UUID `json:"id"`
	Question string    `json:"question"`
	// FieldContext is where it was met, e.g. "textarea, required, Greenhouse".
	FieldContext *string `json:"fieldContext"`
	// Type is the kind of field it was on; nil when not known.
	Type *string `json:"type"`
	// Options are the visible choices of a select, multiselect or boolean, exactly as labelled.
	Options   *[]string `json:"options"`
	JobURL    *string   `json:"jobUrl"`
	CreatedAt time.Time `json:"createdAt"`
}

func from(r models.PendingQuestion) Question {
	q := Question{ID: r.ID, Question: r.Question, FieldContext: r.FieldContext, JobURL: r.JobURL, CreatedAt: r.CreatedAt}
	if r.Type != nil && slices.Contains(apply.QuestionTypes, *r.Type) {
		q.Type = r.Type
	}
	if r.Options != nil && len(*r.Options) > 0 {
		options := []string(*r.Options)
		q.Options = &options
	}
	return q
}

// List is the waiting questions, newest first. withoutDemographic: for an
// AI app, which never sees those.
func List(ctx context.Context, userID uuid.UUID, withoutDemographic bool) ([]Question, error) {
	rows, err := db.Select[models.PendingQuestion](ctx,
		"select * from app.pending_questions where user_id = ? order by created_at desc, id desc", userID)
	if err != nil {
		return nil, err
	}
	// Old sightings remain available if a profile value is removed. Reading
	// this list never changes the answer bank or writes personal details.
	var saved *profile.Profile
	if slices.ContainsFunc(rows, func(r models.PendingQuestion) bool {
		return apply.IsDirect(apply.Question{Label: r.Question})
	}) {
		saved, err = profile.ForFilling(ctx, userID)
		if err != nil {
			return nil, err
		}
	}
	out := make([]Question, 0, len(rows))
	for _, r := range rows {
		if withoutDemographic && answers.IsDemographic(r.Question) {
			continue
		}
		q := from(r)
		if saved != nil && q.Options == nil {
			field := apply.Question{Label: q.Question}
			if q.Type != nil {
				field.Type = *q.Type
			}
			if value, _ := apply.DirectValue(field, saved); value != "" {
				continue
			}
		}
		out = append(out, q)
	}
	return out, nil
}

// Sighting is a question met on a page.
type Sighting struct {
	Question     string
	FieldContext string
	Type         string
	Options      []string
	JobURL       string
}

// Add keeps a question for later. The same normalized question again keeps
// its row, only filling in a type or options an earlier sighting didn't know.
func Add(ctx context.Context, userID uuid.UUID, s Sighting) (Question, error) {
	norm := answers.NormalizeQuestion(s.Question)
	if norm == "" {
		return Question{}, api.Invalid("question", "The question has no words")
	}
	var options *pg.Strings
	if len(s.Options) > 0 {
		o := pg.Strings(s.Options)
		options = &o
	}
	rows, err := db.Select[models.PendingQuestion](ctx, `
		insert into app.pending_questions as p (user_id, question, question_norm, field_context, type, options, job_url)
		values (?, ?, ?, nullif(?, ''), nullif(?, ''), ?, nullif(?, ''))
		on conflict (user_id, question_norm) do update set
			type = coalesce(p.type, excluded.type),
			options = coalesce(p.options, excluded.options),
			updated_at = now()
		returning *`,
		userID, s.Question, norm, s.FieldContext, s.Type, options, s.JobURL)
	if err != nil {
		return Question{}, err
	}
	return from(rows[0]), nil
}

// Reply is the person's answer to a waiting question.
type Reply struct {
	Answer     string
	AnswerType string
	// ForThisJobOnly saves it for the job page the question was met on only.
	ForThisJobOnly bool
}

// Answer saves the answer to the bank (for any job, or for the page the
// question was met on) and takes the question off the list, together.
// refuseDemographic: an AI app answering, which never may for those.
func Answer(ctx context.Context, userID, id uuid.UUID, reply Reply, refuseDemographic bool) (answers.Answer, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (answers.Answer, error) {
		// Locked until the answer is saved: a second answer at once waits, then finds it gone.
		row, err := lock(ctx, userID, id, refuseDemographic)
		if err != nil {
			return answers.Answer{}, err
		}
		in := answers.Input{Question: row.Question, Answer: reply.Answer, AnswerType: reply.AnswerType}
		if reply.ForThisJobOnly {
			if row.JobURL == nil {
				return answers.Answer{}, api.Invalid("forThisJobOnly", "This question has no job page")
			}
			in.ForJobURL = *row.JobURL
		}
		if _, err := db.Exec(ctx, "delete from app.pending_questions where id = ?", id); err != nil {
			return answers.Answer{}, err
		}
		return answers.Save(ctx, userID, in)
	})
}

// Dismiss takes a question off the list unanswered.
func Dismiss(ctx context.Context, userID, id uuid.UUID, refuseDemographic bool) error {
	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := lock(ctx, userID, id, refuseDemographic); err != nil {
			return err
		}
		_, err := db.Exec(ctx, "delete from app.pending_questions where id = ?", id)
		return err
	})
}

func lock(ctx context.Context, userID, id uuid.UUID, refuseDemographic bool) (models.PendingQuestion, error) {
	rows, err := db.Select[models.PendingQuestion](ctx,
		"select * from app.pending_questions where id = ? and user_id = ? for update", id, userID)
	if err != nil {
		return models.PendingQuestion{}, err
	}
	if len(rows) == 0 {
		return models.PendingQuestion{}, api.Fail(api.NotFound, "No such question")
	}
	if refuseDemographic {
		if err := answers.RefuseDemographic(rows[0].Question); err != nil {
			return models.PendingQuestion{}, err
		}
	}
	return rows[0], nil
}
