package prepared

import (
	"cmp"
	"context"
	"slices"
	"uuid"

	"go.laravel.com/db"

	"app/answers"
	"app/apply"
)

// The answer bank learns from each submission. Its writes stay in this one
// small file (saveToBank, markUsed) so they can join the bank's own package
// (app.answers, ported with the profile) without hunting for them.

type bankSave struct {
	question, answer, answerType, key, forJobURL string
}

// learn saves the answers given on a sent application (per job when the
// question depends on it) and counts a use of each bank answer filled in.
func learn(ctx context.Context, userID uuid.UUID, jobURL string, sent []apply.Answer, questions map[string]apply.Question, extra []Extra) error {
	// One person's bank writes go one submission at a time: a bank row is locked by id (a use) or by
	// question (a save), two orders that could cross. This key is taken only here, and nothing here takes
	// another advisory lock, so it can't join a cycle.
	if _, err := db.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended(?, 0))`, "answer_bank:"+userID.String()); err != nil {
		return err
	}
	var used []uuid.UUID
	var saves []bankSave
	save := func(question, answer, answerType string) {
		key := apply.NormalizeQuestion(question)
		if key == "" {
			return
		}
		s := bankSave{question: question, answer: answer, answerType: answerType, key: key}
		if apply.NeedsContext(question) {
			s.forJobURL = jobURL
		}
		saves = append(saves, s)
	}
	for _, a := range sent {
		q := questions[a.QuestionID]
		switch {
		case a.Source == apply.ByBank && a.BankAnswerID != nil:
			if id, err := uuid.Parse(*a.BankAnswerID); err == nil && !slices.Contains(used, id) {
				used = append(used, id)
			}
		case apply.IsCoverLetter(q):
		// The letter belongs to this application, never the answer bank.
		case a.Source == apply.ByProfile || a.Source == apply.ByAI:
			// The profile has it already; our AI's guess the person sent unedited
			// isn't their answer (an edited one comes back as theirs).
		default:
			save(q.Label, a.Value.String(), answerType(q))
		}
	}
	for _, e := range extra {
		if !apply.CoverLetterFile.MatchString(e.Question) {
			save(e.Question, e.Value, "text")
		}
	}

	// In a fixed order, so two submissions never lock the same rows in opposite orders.
	slices.SortFunc(used, func(a, b uuid.UUID) int { return cmp.Compare(a.String(), b.String()) })
	for _, id := range used {
		if err := markUsed(ctx, userID, id, jobURL); err != nil {
			return err
		}
	}
	slices.SortFunc(saves, func(a, b bankSave) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.forJobURL, b.forJobURL))
	})
	for _, s := range saves {
		if err := saveToBank(ctx, userID, s); err != nil {
			return err
		}
	}
	return nil
}

// saveToBank saves an answer, or updates the one saved for the same question
// (and job). The polished version stays only while the answer is the same;
// without one, our AI is asked for one (queued once the transaction commits).
func saveToBank(ctx context.Context, userID uuid.UUID, s bankSave) error {
	saved, err := db.SelectOne[answers.Polishable](ctx, `
		insert into app.answers (user_id, question, question_norm, phrasings, answer, answer_type, for_job_url)
		values (?, ?, ?, array[?::text], ?, ?, ?)
		on conflict (user_id, question_norm, for_job_url) do update set
			question = excluded.question,
			answer = excluded.answer,
			polished = case when app.answers.answer = excluded.answer then app.answers.polished end,
			phrasings = case when excluded.question = any(app.answers.phrasings) then app.answers.phrasings
				else array_append(app.answers.phrasings, excluded.question) end,
			answer_type = excluded.answer_type,
			updated_at = now()
		returning id, question, answer, answer_type, polished, polish_asked_for`,
		userID, s.question, s.key, s.question, s.answer, s.answerType, s.forJobURL)
	if err != nil {
		return err
	}
	return answers.QueuePolish(ctx, userID, saved)
}

// markUsed counts one more use of a bank answer, now, on this job page. One
// statement, so concurrent uses all count; one deleted meanwhile has nothing to count.
func markUsed(ctx context.Context, userID, id uuid.UUID, jobURL string) error {
	_, err := db.Exec(ctx, `
		update app.answers set times_used = times_used + 1, last_used_at = now(), updated_at = now(),
			job_urls = case when ?::text = any(job_urls) then job_urls else array_append(job_urls, ?::text) end
		where id = ? and user_id = ?`, jobURL, jobURL, id, userID)
	return err
}

// answerType is how the bank files an answer to this question.
func answerType(q apply.Question) string {
	switch q.Type {
	case "select", "multiselect":
		return "select"
	case "boolean", "number":
		return q.Type
	}
	return "text"
}
