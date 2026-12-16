package fit

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/ai"
	"app/ai/generate"
	"app/ai/tasks"
	"app/api"
	"app/models"
	"app/pg"
	"app/services"
)

// ratingTimeout covers a full fit at its worst: two calls (ReadJob,
// RateRequirements), each up to two attempts (generate's repair), each
// attempt a request of two minutes that the SDK may send twice.
const ratingTimeout = 2*2*2*2*time.Minute + time.Minute

// Rating is the queued work of one claimed fit: our AI rates it and the row
// becomes done or failed. ClaimedAt is the row's updated_at at the claim: a
// row claimed again since (it went stale) is no longer this job's to touch.
// Text is the job's text as claimed (job_hash is its hash).
type Rating struct {
	FitID     uuid.UUID `json:"fitId"`
	UserID    uuid.UUID `json:"userId"`
	ClaimedAt time.Time `json:"claimedAt"`
	Text      string    `json:"text"`
}

// JobOptions gives a second try for a worker killed mid-run (a deploy): the
// queue reclaims it, and the row, still rating, is rated again. A run that
// ends marks the row, so a second try after it finds nothing to do.
func (Rating) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Timeout: ratingTimeout}
}

func (j Rating) Handle(ctx context.Context) error {
	rows, err := db.Select[models.JobFit](ctx,
		"select * from app.job_fits where id = ? and user_id = ? and status = 'rating' and updated_at = ?",
		j.FitID, j.UserID, j.ClaimedAt)
	if err != nil || len(rows) == 0 {
		// Gone with its account, or done, failed or claimed again since.
		return err
	}
	err = j.rate(ctx, rows[0])
	if err == nil {
		return nil
	}
	code := api.AIFailed
	if coded, ok := errors.AsType[*api.Error](aiFailure(err)); ok {
		code = coded.Code
	}
	// Marked even when the attempt's time ran out and its ctx ended.
	if _, markErr := db.Exec(context.WithoutCancel(ctx), `
		update app.job_fits set status = 'failed', failure = ?, updated_at = now()
		where id = ? and status = 'rating' and updated_at = ?`,
		string(code), j.FitID, j.ClaimedAt); markErr != nil {
		return errors.Join(err, markErr)
	}
	if errors.Is(err, generate.ErrFailed) || errors.Is(err, generate.ErrUnavailable) || errors.Is(err, tasks.ErrInvalid) {
		// The person sees why; nothing for us to retry.
		slog.InfoContext(ctx, "fit not rated", "fit", j.FitID, "error", err)
		return nil
	}
	return err
}

// rate asks our AI and stores the result as done, with the hash of the
// profile it read.
func (j Rating) rate(ctx context.Context, row models.JobFit) error {
	g, err := generate.Require(services.From(ctx).AI)
	if err != nil {
		return err
	}
	p, err := profileOf(ctx, j.UserID)
	if err != nil {
		return err
	}
	profileHash, err := hashOf(p)
	if err != nil {
		return err
	}
	r, err := run(ctx, g, j.UserID, row.JobID, j.Text, p, Depth(row.Depth))
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `
		update app.job_fits set status = 'done', failure = null, score = ?, verdict = ?, strengths = ?, gaps = ?,
			requirements = ?, profile_hash = ?, updated_at = now()
		where id = ? and status = 'rating' and updated_at = ?`,
		r.score, r.verdict, r.strengths, r.gaps, db.NewJSON(r.requirements), profileHash, j.FitID, j.ClaimedAt)
	return err
}

// result is what our AI said of a fit.
type result struct {
	score        int16
	verdict      string
	strengths    pg.Strings
	gaps         pg.Strings
	requirements []Requirement
}

// run asks our AI for the fit at depth.
func run(ctx context.Context, g generate.Generator, userID uuid.UUID, jobID *uuid.UUID, text string, p ai.Profile, depth Depth) (result, error) {
	meta := map[string]any{"depth": string(depth)}
	if jobID != nil {
		meta["jobId"] = jobID.String()
	}
	caller := generate.ForUser(userID.String(), meta)
	if depth == Quick {
		r, err := tasks.RateRelevance(ctx, g, caller, p, text)
		if err != nil {
			return result{}, err
		}
		return result{int16(r.Score), r.Verdict, pg.Strings(r.Strengths), pg.Strings(r.Gaps), []Requirement{}}, nil
	}
	r, err := tasks.RateRequirements(ctx, g, caller, p, text)
	if err != nil {
		return result{}, err
	}
	rating := r.Rating
	requirements := make([]Requirement, len(rating.Criteria))
	for i, c := range rating.Criteria {
		requirements[i] = Requirement{
			Requirement: c.Requirement, MustHave: c.MustHave, Relevance: c.Relevance, Score: c.Score,
			Evidence: c.EvidenceQuotes, Commentary: c.Commentary, NotShown: c.NotObserved,
		}
	}
	return result{int16(rating.OverallScore), rating.Verdict, pg.Strings(rating.Strengths), pg.Strings(rating.Gaps), requirements}, nil
}
