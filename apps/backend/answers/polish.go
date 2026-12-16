package answers

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"unicode/utf8"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/rate"

	"app/ai/generate"
	"app/ai/tasks"
	"app/apply"
	"app/limits"
	"app/plans"
	"app/services"
)

// Polishing: a saved answer, as one clean sentence beside what the person
// wrote ("two weeks" → "I can start two weeks after accepting an offer."),
// for filling later forms. Our AI writes it after a save, as a queued job;
// the answer stays the truth, and any change to it drops the polish (Save,
// Update and the bank's learning from a submission all do). Each answer is
// asked about once (polish_asked_for), so a polish the person cleared, or
// one the model found nothing to clean in, isn't asked for again.

// PolishCap is how many answers our AI polishes per person per day.
var PolishCap = limits.Daily{Bucket: "ai.polish", Free: plans.All[plans.Free].DailyPolishes, Paid: plans.All[plans.Pro].DailyPolishes}

// Polishing is the queued job that writes one answer's polished version.
type Polishing struct {
	AnswerID uuid.UUID `json:"answerId"`
	UserID   uuid.UUID `json:"userId"`
	// Answer is the answer it polishes: changed meanwhile, nothing is written.
	Answer string `json:"answer"`
}

func (Polishing) JobOptions() queue.Options {
	return queue.Options{Tries: 1}
}

func (j Polishing) Handle(ctx context.Context) error {
	ai, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		return nil // the key went away after it was queued: the answer stays as written
	}
	// Still wanted? Checked before the cap is spent: a person typing queues
	// one job per save, and only the last answer is still there.
	const stillWanted = `id = ? and user_id = ? and answer = ? and polished is null and polish_asked_for is distinct from answer`
	rows, err := db.Select[struct {
		Question string `db:"question"`
	}](ctx, `select question from app.answers where `+stillWanted, j.AnswerID, j.UserID, j.Answer)
	if err != nil || len(rows) == 0 {
		return err // deleted, changed, polished or already asked meanwhile
	}
	if apply.IsDirect(apply.Question{Label: rows[0].Question}) {
		return nil
	}
	if err := PolishCap.Take(ctx, j.UserID); err != nil {
		if _, ok := errors.AsType[*rate.TooManyAttemptsError](err); ok {
			return nil // today's polishing is spent: the next save of it asks again
		}
		return err
	}
	// Claimed in one statement, so two jobs for the same answer ask once.
	claimed, err := db.Exec(ctx, `update app.answers set polish_asked_for = answer where `+stillWanted, j.AnswerID, j.UserID, j.Answer)
	if err != nil {
		return err
	}
	if n, _ := claimed.RowsAffected(); n == 0 {
		return nil
	}
	polished, err := tasks.PolishAnswer(ctx, ai, generate.ForUser(j.UserID.String(), map[string]any{"answerId": j.AnswerID.String()}), rows[0].Question, j.Answer)
	if errors.Is(err, generate.ErrFailed) || errors.Is(err, tasks.ErrInvalid) {
		slog.InfoContext(ctx, "answer not polished", "answer", j.AnswerID, "error", err)
		return nil
	}
	if err != nil || polished == "" {
		return err // "": nothing to clean up, and polish_asked_for keeps it from being asked again
	}
	// Only onto the same answer, still unpolished: an edit meanwhile wins.
	_, err = db.Exec(ctx, `update app.answers set polished = ? where id = ? and user_id = ? and answer = ? and polished is null`,
		polished, j.AnswerID, j.UserID, j.Answer)
	return err
}

// Polishable is a saved answer as polishing needs it.
type Polishable struct {
	ID         uuid.UUID `db:"id"`
	Question   string    `db:"question"`
	Answer     string    `db:"answer"`
	AnswerType string    `db:"answer_type"`
	Polished   *string   `db:"polished"`
	// PolishAskedFor: the answer our AI was last asked to polish.
	PolishAskedFor *string `db:"polish_asked_for"`
}

// QueuePolish queues a polish of a just-saved answer when it has none, our AI
// wasn't asked about this same answer before, and it is worth one: free text on one line, short, not demographic (never sent to a
// model) and not job-dependent (a "why us?" answer is the person's own
// words for one employer). Without our AI it does nothing.
func QueuePolish(ctx context.Context, userID uuid.UUID, a Polishable) error {
	if services.From(ctx).AI == nil || !worthPolishing(a) {
		return nil
	}
	_, err := queue.Dispatch(ctx, Polishing{AnswerID: a.ID, UserID: userID, Answer: a.Answer})
	return err
}

func worthPolishing(a Polishable) bool {
	answer := strings.TrimSpace(a.Answer)
	asked := a.PolishAskedFor != nil && *a.PolishAskedFor == a.Answer
	return a.Polished == nil && !asked && a.AnswerType == "text" && answer != "" &&
		!strings.Contains(answer, "\n") && utf8.RuneCountInString(answer) <= tasks.PolishMaxChars &&
		!IsDemographic(a.Question) && !apply.NeedsContext(a.Question) && !apply.IsDirect(apply.Question{Label: a.Question})
}
