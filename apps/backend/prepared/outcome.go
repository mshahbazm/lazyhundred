package prepared

import (
	"context"
	"strings"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/apply"
	"app/models"
	"app/tracker"
)

// Outcome is what the extension saw happen to an application it opened.
type Outcome struct {
	// Kind is submitted, skipped, needs_you, failed, or release (put an
	// unfinished item back to ready: tab closed, batch stopped).
	Kind string
	// Reason: why it needs the person (needs_you) or failed.
	Reason string
	// Answers are what was in the form when the person submitted: their edits win.
	Answers []SentAnswer
	// Extra are fields on the page that weren't in the plan and the person filled.
	Extra []Extra
	// ResumeID is the CV attached, when the extension says.
	ResumeID *uuid.UUID
}

// SentAnswer is one answer as it was on the page.
type SentAnswer struct {
	QuestionID string
	Value      apply.Value
}

// Extra is a field the plan didn't have.
type Extra struct {
	Question string
	Value    string
}

// RecordOutcome records what the extension saw. A submission records the
// application and teaches the answer bank, in one transaction.
func RecordOutcome(ctx context.Context, userID, id uuid.UUID, o Outcome) (Summary, error) {
	now := date.Now(ctx)
	row, err := ownRow(ctx, userID, id)
	if err != nil {
		return Summary{}, err
	}
	var moved *models.PreparedApplication
	switch o.Kind {
	case "release":
		moved, err = selectRow(ctx, `
			update app.prepared_applications set status = 'ready', started_at = null, updated_at = now()
			where id = ? and user_id = ? and status = 'applying' returning *`, id, userID)
		if moved == nil && err == nil {
			moved = &row
		}
	case "skipped", "needs_you", "failed":
		// Only an open item moves; anything else (sent, already skipped…) is answered as it is.
		sets := map[string]string{
			"skipped":   `status = 'skipped', reason = null, finished_at = ?`,
			"needs_you": `status = 'needs_you', reason = ?, started_at = null`,
			"failed":    `status = 'failed', reason = ?, finished_at = ?`,
		}[o.Kind]
		args := map[string][]any{
			"skipped":   {now},
			"needs_you": {o.Reason},
			"failed":    {o.Reason, now},
		}[o.Kind]
		moved, err = selectRow(ctx, `update app.prepared_applications set `+sets+`, updated_at = now()
			where id = ? and user_id = ? and status in (?) returning *`, append(args, id, userID, db.In(open))...)
	default:
		moved, err = submit(ctx, userID, id, o)
	}
	if err != nil {
		return Summary{}, err
	}
	if moved == nil {
		current, err := ownRow(ctx, userID, id)
		if err != nil {
			return Summary{}, err
		}
		moved = &current
	}
	return summaryOf(*moved), nil
}

// submit claims the submission once and records it; nil when it was told
// before (or about an item never queued): nothing happens again.
func submit(ctx context.Context, userID, id uuid.UUID, o Outcome) (*models.PreparedApplication, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (*models.PreparedApplication, error) {
		// The row as it is now, locked: answers saved since the first read are part of what was sent.
		current, err := lockRow(ctx, userID, "id", id)
		if err != nil || current == nil || current.Status == apply.Submitted || current.Status == apply.Preparing {
			return nil, err
		}
		questions := map[string]apply.Question{}
		for _, q := range current.Questions.V {
			questions[q.ID] = q
		}
		extra := keptExtra(o.Extra, current.Questions.V)
		final := finalAnswers(current, questions, o.Answers)

		claimed, err := updateRow(ctx, current.ID, `status = 'submitted', reason = null, answers = ?, finished_at = ?, updated_at = now()`,
			db.NewJSON(final), date.Now(ctx))
		if err != nil {
			return nil, err
		}
		sent := make([]models.QuestionAnswer, 0, len(final)+len(extra))
		for _, a := range final {
			sent = append(sent, models.QuestionAnswer{Question: questions[a.QuestionID].Label, Answer: a.Value.String()})
		}
		for _, e := range extra {
			sent = append(sent, models.QuestionAnswer{Question: e.Question, Answer: e.Value})
		}
		// The CV the extension says it attached, unless it's gone (deleted
		// while the page was open): the application was sent either way, so
		// it is recorded with the planned CV rather than lost.
		resumeID := claimed.ResumeID
		if o.ResumeID != nil {
			owned, err := tracker.OwnsResume(ctx, userID, *o.ResumeID)
			if err != nil {
				return nil, err
			}
			if owned {
				resumeID = o.ResumeID
			}
		}
		application, err := tracker.Record(ctx, userID, tracker.RecordInput{
			URL: claimed.URL, Title: claimed.Title, Company: claimed.Company, ATS: claimed.ATS,
			Source: "extension", ResumeID: resumeID, CoverLetter: claimed.CoverLetter, Answers: &sent,
		}, &claimed.JobID)
		if err != nil {
			return nil, err
		}
		saved, err := updateRow(ctx, claimed.ID, `application_id = ?, updated_at = now()`, application.ID)
		if err != nil {
			return nil, err
		}
		if err := learn(ctx, userID, claimed.URL, final, questions, extra); err != nil {
			return nil, err
		}
		return &saved, nil
	})
}

// finalAnswers are what was on the page when the person sent it: their edits
// win, in the form's order.
func finalAnswers(row *models.PreparedApplication, questions map[string]apply.Question, sent []SentAnswer) []apply.Answer {
	final := map[string]apply.Answer{}
	for _, a := range row.Answers.V {
		final[a.QuestionID] = a
	}
	for _, a := range sent {
		q, ok := questions[a.QuestionID]
		if !ok || apply.IsLeftToPage(q) {
			continue
		}
		value := cleaned(a.Value)
		before, had := final[q.ID]
		switch {
		case value.IsBlank():
			delete(final, q.ID)
		case !had || !before.Value.Same(value):
			final[q.ID] = apply.Answer{QuestionID: q.ID, Value: value, Source: apply.ByPerson}
		}
	}
	out := []apply.Answer{}
	for _, q := range row.Questions.V {
		if a, ok := final[q.ID]; ok {
			out = append(out, a)
		}
	}
	return out
}

func cleaned(v apply.Value) apply.Value {
	if !v.IsList {
		return apply.TextValue(strings.TrimSpace(v.Text))
	}
	var items []string
	for _, item := range v.List {
		if strings.TrimSpace(item) != "" {
			items = append(items, item)
		}
	}
	return apply.ListValue(items)
}

// keptExtra drops empty fields and demographic ones: by the shared rule, and
// by the form's own flag on a question of the same wording (the extension
// may send one of the plan's questions as an extra). Demographic answers are
// never kept.
func keptExtra(extra []Extra, questions []apply.Question) []Extra {
	flagged := map[string]bool{}
	for _, q := range questions {
		if q.Demographic {
			if key := apply.NormalizeQuestion(q.Label); key != "" {
				flagged[key] = true
			}
		}
	}
	var out []Extra
	for _, e := range extra {
		if strings.TrimSpace(e.Question) == "" || strings.TrimSpace(e.Value) == "" {
			continue
		}
		if apply.IsDemographic(e.Question) || flagged[apply.NormalizeQuestion(e.Question)] {
			continue
		}
		out = append(out, e)
	}
	return out
}
