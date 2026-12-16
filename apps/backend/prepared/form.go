package prepared

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"uuid"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/api"
	"app/apply"
	"app/directory"
	"app/forms"
	"app/models"
	"app/writing"
)

// An explicitly saved or cleared letter belongs to this application. Only
// seed a new letter from the Free user's profile, even without an AI key.
func prefillLetter(ctx context.Context, row *models.PreparedApplication, questions []apply.Question, known facts) *string {
	if row.CoverLetter != nil || row.PreparedBy != nil {
		return row.CoverLetter
	}
	if known.profile == nil || writing.CoverLetterCap.LimitFor(ctx, models.CurrentUser(ctx)) > 0 {
		return nil
	}
	for _, q := range questions {
		if apply.FitsLetter(q, &known.profile.CoverLetter) {
			return &known.profile.CoverLetter
		}
	}
	return nil
}

// GetForm is the job's application form, prefilled from the profile and the
// answer bank (no AI); our AI is then asked, as a queued job, for what that
// left blank (answering.go). It makes the queue row (preparing) on first read. The
// person's row takes the job's shared form (forms.ForJob, read from the ATS
// at most once a day for everyone) when it never had one (also for a row
// queued unread), and again once that is a day old while still being
// prepared; the row keeps its own copy of the questions, with the person's
// answers. A read of the ATS runs to its end even when the caller leaves,
// since it is saved for everyone.
func GetForm(ctx context.Context, userID, jobID uuid.UUID) (Form, error) {
	now := date.Now(ctx)
	j, err := loadJob(ctx, jobID)
	if err != nil {
		return Form{}, err
	}
	before, err := findRow(ctx, userID, "job_id", jobID)
	if err != nil {
		return Form{}, err
	}
	known, err := loadFacts(ctx, userID)
	if err != nil {
		return Form{}, err
	}
	// A closed job is shown as it was prepared (never read again); one never prepared is refused.
	if before != nil && (!isIn(before.Status, editable) || j.Status != "open") {
		return formOf(*before, known.resumes), nil
	}
	if j.Status != "open" {
		return Form{}, api.Invalid("jobId", "This job is closed")
	}

	// The network read happens outside any lock; the merge below works on the row as it is then.
	var read *forms.Result
	if isDue(before, now) {
		result, err := forms.ForJob(ctx, j.ID, j.form())
		if err != nil {
			return Form{}, err
		}
		read = &result
	}
	// A failed read isn't stamped, so the next call tries again; an unreadable form is, for a day.
	settled := read != nil && read.Outcome != forms.Failed

	saved, err := db.TransactionValue(ctx, func(ctx context.Context) (models.PreparedApplication, error) {
		if _, err := db.Exec(ctx, `
			insert into app.prepared_applications (user_id, job_id, employer_id, url, ats, title, company)
			values (?, ?, ?, ?, ?, ?, ?) on conflict do nothing`,
			userID, j.ID, j.EmployerID, forms.ApplyPageURL(j.form()), j.Source, j.Title, j.Company); err != nil {
			return models.PreparedApplication{}, err
		}
		row, err := lockRow(ctx, userID, "job_id", jobID)
		if err != nil {
			return models.PreparedApplication{}, err
		}
		if row == nil {
			return models.PreparedApplication{}, notInQueue() // removed meanwhile
		}
		if !isIn(row.Status, editable) {
			return *row, nil // moved on meanwhile (started, sent): leave it
		}
		// A form captured on the page meanwhile wins over the ATS read.
		fresh := settled && row.FormSource != apply.FromPage
		questions, source := row.Questions.V, row.FormSource
		if fresh && read.Outcome == forms.Read {
			questions, source = read.Questions, apply.FromATS
		}
		letter := prefillLetter(ctx, row, questions, known)
		answers, gaps := apply.Prefill(questions, row.Answers.V, known.forJob(j.pageURLs()), letter)
		sets := `questions = ?, answers = ?, gaps = ?, title = ?, company = ?, cover_letter = ?, updated_at = now()`
		args := []any{db.NewJSON(questions), db.NewJSON(answers), gaps, j.Title, j.Company, letter}
		// Stamped with the shared form's read, so the row is due again exactly when that is a day old.
		if fresh {
			sets += `, form_source = ?, form_read_at = ?`
			args = append(args, source, read.ReadAt)
		}
		return updateRow(ctx, row.ID, sets, args...)
	})
	if err != nil {
		return Form{}, err
	}
	askAILater(ctx, saved)
	return formOf(saved, known.resumes), nil
}

// isDue says whether the form should be read from the ATS now.
func isDue(before *models.PreparedApplication, now time.Time) bool {
	if before == nil {
		return true
	}
	if before.FormSource == apply.FromPage {
		return false
	}
	readAt := before.FormReadAt
	return readAt == nil || (before.Status == apply.Preparing && readAt.Before(now.Add(-forms.Stale)))
}

// Field is a field a request may send, or leave out; a nil Value clears it.
type Field[T any] struct {
	Set   bool
	Value *T
}

// AnswerInput is one answer to save; a nil Value removes the answer.
type AnswerInput struct {
	QuestionID string
	Value      *apply.Value
}

// SaveInput is what save_answers (and the dashboard) sends.
type SaveInput struct {
	Answers     []AnswerInput
	ResumeID    Field[uuid.UUID]
	CoverLetter Field[string]
}

// SaveAnswers saves answers from the person's AI or the person's own edits
// (by says whose). All or nothing: one bad answer refuses the lot, with a
// message per answer (answers.3.value).
func SaveAnswers(ctx context.Context, userID, jobID uuid.UUID, in SaveInput, by apply.AnswerSource) (Form, error) {
	resumes, err := loadResumes(ctx, userID)
	if err != nil {
		return Form{}, err
	}
	// Locked from read to write: two saves at once each merge into the other's answers.
	saved, err := db.TransactionValue(ctx, func(ctx context.Context) (models.PreparedApplication, error) {
		row, err := selectRow(ctx, `select * from app.prepared_applications where user_id = ? and job_id = ? and `+directory.AccessibleRecordSQL+` for update`, userID, jobID, directory.AccessLimit(ctx))
		if err != nil {
			return models.PreparedApplication{}, err
		}
		if row == nil {
			return models.PreparedApplication{}, apiNotFound("Read the form first (get_application_form)")
		}
		if !isIn(row.Status, editable) {
			return models.PreparedApplication{}, notEditable(row.Status)
		}

		questions := map[string]apply.Question{}
		for _, q := range row.Questions.V {
			questions[q.ID] = q
		}
		var refused validation.Errors
		changed := map[string]bool{}
		var given []apply.Answer
		for i, a := range in.Answers {
			q, ok := questions[a.QuestionID]
			if !ok {
				message := "No such question on this form"
				if len(row.Questions.V) == 0 {
					message = "This form couldn't be read ahead of time, so it has no questions to answer"
				}
				refused.Add(fmt.Sprintf("answers.%d.questionId", i), message)
				continue
			}
			changed[q.ID] = true
			given = slicesDelete(given, q.ID)
			if a.Value == nil {
				continue
			}
			value, problem := checkAnswer(q, *a.Value)
			if problem != "" {
				refused.Add(fmt.Sprintf("answers.%d.value", i), problem)
				continue
			}
			given = append(given, apply.Answer{QuestionID: q.ID, Value: value, Source: by})
		}
		if in.ResumeID.Set && in.ResumeID.Value != nil && !hasResume(resumes, *in.ResumeID.Value) {
			refused.Add("resumeId", "No such CV")
		}
		if len(refused) > 0 {
			return models.PreparedApplication{}, &web.InputError{Fields: refused}
		}

		merged := []apply.Answer{}
		for _, a := range row.Answers.V {
			if !changed[a.QuestionID] {
				merged = append(merged, a)
			}
		}
		merged = append(merged, given...)
		// The person correcting what their AI prepared doesn't make it theirs.
		preparedBy := "person"
		if by == apply.ByAgent {
			preparedBy = "agent"
		} else if row.PreparedBy != nil {
			preparedBy = *row.PreparedBy
		}
		if in.CoverLetter.Set {
			row.CoverLetter = nil
			if in.CoverLetter.Value != nil && strings.TrimSpace(*in.CoverLetter.Value) != "" {
				row.CoverLetter = new(strings.TrimSpace(*in.CoverLetter.Value))
			}
		}
		sets := `answers = ?, gaps = ?, prepared_by = ?, updated_at = now()`
		args := []any{db.NewJSON(merged), apply.CountGaps(row.Questions.V, merged, len(resumes) > 0, row.CoverLetter), preparedBy}
		if in.ResumeID.Set {
			sets += `, resume_id = ?`
			args = append(args, in.ResumeID.Value)
		}
		if in.CoverLetter.Set {
			sets += `, cover_letter = ?`
			args = append(args, row.CoverLetter)
		}
		return updateRow(ctx, row.ID, sets, args...)
	})
	if err != nil {
		return Form{}, err
	}
	return formOf(saved, resumes), nil
}

// updateRow sets columns on a row and returns it as written.
func updateRow(ctx context.Context, id uuid.UUID, sets string, args ...any) (models.PreparedApplication, error) {
	return db.SelectOne[models.PreparedApplication](ctx,
		`update app.prepared_applications set `+sets+` where id = ? returning *`, append(args, id)...)
}

func slicesDelete(answers []apply.Answer, questionID string) []apply.Answer {
	out := answers[:0]
	for _, a := range answers {
		if a.QuestionID != questionID {
			out = append(out, a)
		}
	}
	return out
}

func hasResume(resumes []resume, id uuid.UUID) bool {
	for _, r := range resumes {
		if r.ID == id {
			return true
		}
	}
	return false
}

var (
	emailShape  = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	hasScheme   = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)
	numberShape = regexp.MustCompile(`^-?\d[\d,]*(\.\d+)?$`)
	dateLayouts = []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04", "2006/01/02", "01/02/2006", "Jan 2, 2006", "January 2, 2006", "2 January 2006"}
)

// checkAnswer checks an answer as the person's AI (or the person) sent it
// against the question; a problem is said in words for the AI to fix.
func checkAnswer(q apply.Question, v apply.Value) (apply.Value, string) {
	// The shared rule too, whatever the form said: never trust a flag alone.
	if q.Demographic || apply.IsDemographic(q.Label) {
		return v, "Demographic questions stay with the person: leave this one out"
	}
	if q.Type == "file" {
		return v, "Files are attached by the extension: choose the CV with resumeId"
	}
	if q.Type == "multiselect" {
		var picked []string
		seen := map[string]bool{}
		for _, item := range v.Items() {
			fit := apply.FitOption(item, q.Options)
			if fit == "" {
				return v, fmt.Sprintf("%q is not one of the options: %s", item, optionList(q))
			}
			if !seen[fit] {
				seen[fit] = true
				picked = append(picked, fit)
			}
		}
		if len(picked) == 0 {
			return v, "Pick at least one option, or send null to leave it out"
		}
		return apply.ListValue(picked), ""
	}
	if v.IsList {
		return v, "Send one value for this question, not a list"
	}
	text := strings.TrimSpace(v.Text)
	switch {
	case text == "":
		return v, "Empty answer: send null to leave it out"
	case q.Type == "select" || q.Type == "boolean":
		if fit := apply.FitOption(text, q.Options); fit != "" {
			return apply.TextValue(fit), ""
		}
		return v, "Use one of the options exactly: " + optionList(q)
	case q.MaxLength != nil && len([]rune(text)) > *q.MaxLength:
		return v, fmt.Sprintf("Too long: at most %d characters", *q.MaxLength)
	case q.Type == "email" && !emailShape.MatchString(text):
		return v, "Not an email address"
	case q.Type == "url" && !isWebAddress(text):
		return v, "Not a web address"
	case q.Type == "number" && !numberShape.MatchString(text):
		return v, "Not a number"
	case q.Type == "date" && !isDate(text):
		return v, "Not a date (use YYYY-MM-DD)"
	}
	return apply.TextValue(text), ""
}

// optionList names the options, " | " between them (labels often have commas).
func optionList(q apply.Question) string {
	labels := make([]string, 0, len(q.Options))
	for _, o := range q.Options {
		labels = append(labels, o.Label)
	}
	if len(labels) > 12 {
		return fmt.Sprintf("%s | … (%d in all)", strings.Join(labels[:12], " | "), len(labels))
	}
	return strings.Join(labels, " | ")
}

func isWebAddress(text string) bool {
	if !hasScheme.MatchString(text) {
		text = "https://" + text
	}
	u, err := url.Parse(text)
	return err == nil && (u.Host != "" || u.Opaque != "")
}

func isDate(text string) bool {
	for _, layout := range dateLayouts {
		if _, err := time.Parse(layout, text); err == nil {
			return true
		}
	}
	return false
}

// UnmarshalJSON notes that the field was sent; null sends it empty.
func (f *Field[T]) UnmarshalJSON(data []byte) error {
	f.Set = true
	if string(data) == "null" {
		f.Value = nil
		return nil
	}
	f.Value = new(T)
	return json.Unmarshal(data, f.Value)
}
