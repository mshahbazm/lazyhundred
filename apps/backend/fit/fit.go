// Package fit is "how well does this job fit me?" for one person and one job:
// a 1–10 score with a verdict, strengths and gaps (quick, one AI call:
// tasks.RateRelevance), or the same with every requirement rated against
// the profile (full: tasks.ReadJob + RateRequirements, ceilings enforced in
// code). The extension, the dashboard and the MCP all ask through Score and
// follow the answer with Find.
//
// A fit is stored per person, job and depth (app.job_fits), so every client
// shows the same one and the AI runs once. Score claims the row as `rating`
// and queues the AI's work (Rating, rating.go); the row becomes `done` or
// `failed`, and clients ask again until it is no longer rating. A request
// that finds the row already rating takes that row and starts nothing, so
// the AI runs once and the cap counts once. A done fit stays current while
// the profile as the prompt sees it (ai.Anonymized) and the job's text are
// unchanged; after either changes, the next Score rates it again. A full fit
// answers a quick question too. Only a claimed rating counts against the
// day's cap (Cap): a stored answer, a rating already under way, and input
// refused before the AI cost nothing.
package fit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/queue"

	"app/ai"
	"app/ai/generate"
	"app/ai/tasks"
	"app/api"
	"app/limits"
	"app/models"
	"app/pg"
	"app/plans"
	"app/profile"
	"app/services"
)

// Depth is how far a fit goes.
type Depth string

const (
	// Quick is one call: the score, verdict, strengths and gaps.
	Quick Depth = "quick"
	// Full reads the job's requirements and rates each against the profile.
	Full Depth = "full"
)

// Status is where a fit is.
type Status string

const (
	// StatusRating: our AI is working on it (the queued Rating); ask again.
	StatusRating Status = "rating"
	// StatusDone: the score is in.
	StatusDone Status = "done"
	// StatusFailed: no score; Failure says why. Scoring again starts over.
	StatusFailed Status = "failed"
)

// Cap is how many fits the AI works out for one person a day, by plan.
var Cap = limits.Daily{Bucket: "fit", Free: plans.All[plans.Free].DailyFits, Paid: plans.All[plans.Pro].DailyFits}

// Fit is one person's fit for one job (JobFit in packages/shared/src/contracts/fit.ts).
type Fit struct {
	ID uuid.UUID `json:"id"`
	// JobID is the directory job scored, when the page is one; nil for a page we don't list.
	JobID  *uuid.UUID `json:"jobId"`
	Depth  Depth      `json:"depth"`
	Status Status     `json:"status"`
	// Score is 1–10 once done.
	Score     *int     `json:"score"`
	Verdict   *string  `json:"verdict"`
	Strengths []string `json:"strengths"`
	Gaps      []string `json:"gaps"`
	// Requirements are a full fit's, each rated; empty on a quick one.
	Requirements []Requirement `json:"requirements"`
	// Failure is the error code a failed fit ended with (AI_FAILED, AI_UNAVAILABLE, NO_WORK_HISTORY).
	Failure *api.Code `json:"failure"`
	// UpdatedAt is when the rating started, or when it was done or failed.
	UpdatedAt time.Time `json:"updatedAt"`
}

// Requirement is one of the job's requirements, rated against the profile.
type Requirement = models.FitRequirement

// staleAfter is when a row still rating reads as failed and may be claimed
// again: past a first attempt cut off by a killed worker (a deploy), the
// queue's reclaim of it a minute later and a whole second attempt.
const staleAfter = 2*ratingTimeout + 5*time.Minute

// Current is what the person's fit for the job shows: the stored done fit
// while it is still current (full before quick), and a rating under way or
// failed since then. Either may be nil.
func Current(ctx context.Context, userID uuid.UUID, t Target) (done, working *Fit, err error) {
	p, err := profileOf(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	profileHash, err := hashOf(p)
	if err != nil {
		return nil, nil, err
	}
	done, err = stored(ctx, userID, t, profileHash, Quick)
	if err != nil {
		return nil, nil, err
	}
	rows, err := db.Select[models.JobFit](ctx, `
		select * from app.job_fits
		where user_id = ? and job_key = ? and status <> 'done'
		order by updated_at desc limit 1`,
		userID, t.key)
	if err != nil || len(rows) == 0 || (done != nil && !rows[0].UpdatedAt.After(done.UpdatedAt)) {
		return done, nil, err
	}
	w := fitOf(rows[0])
	return done, &w, nil
}

// Find is one of the person's fits by id, to follow a rating: NOT_FOUND for
// someone else's.
func Find(ctx context.Context, userID, id uuid.UUID) (Fit, error) {
	rows, err := db.Select[models.JobFit](ctx, "select * from app.job_fits where id = ? and user_id = ?", id, userID)
	if err != nil {
		return Fit{}, err
	}
	if len(rows) == 0 {
		return Fit{}, api.Fail(api.NotFound, "No such fit")
	}
	return fitOf(rows[0]), nil
}

// Score is the person's fit for the job at depth: the stored one while it is
// current, the rating already under way, or a new rating claimed (counted
// against Cap) and queued, answered as `rating`: follow it with Find.
// AI_UNAVAILABLE without an AI key, NO_WORK_HISTORY when the profile
// has no work to judge by, RATE_LIMITED past the cap.
func Score(ctx context.Context, user *models.User, t Target, depth Depth) (Fit, error) {
	if Cap.LimitFor(ctx, user) == 0 {
		return Fit{}, api.Fail(api.Forbidden, "Fit reports require Pro")
	}
	p, err := profileOf(ctx, user.ID)
	if err != nil {
		return Fit{}, err
	}
	profileHash, err := hashOf(p)
	if err != nil {
		return Fit{}, err
	}
	if fit, err := stored(ctx, user.ID, t, profileHash, depth); err != nil || fit != nil {
		return deref(fit), err
	}
	if _, err := generate.Require(services.From(ctx).AI); err != nil {
		return Fit{}, aiFailure(err)
	}
	if len(p.Work) == 0 {
		return Fit{}, api.Fail(api.NoWorkHistory, "The profile has no work experience to judge a fit by")
	}
	return db.TransactionValue(ctx, func(ctx context.Context) (Fit, error) {
		// Two requests at once (the page's panel and the side panel, two
		// tabs) meet at the row: the second finds it rating and takes it.
		claimed, err := db.Select[models.JobFit](ctx, `
			insert into app.job_fits (user_id, job_id, job_key, depth, status, profile_hash, job_hash)
			values (?, ?, ?, ?, 'rating', ?, ?)
			on conflict (user_id, job_key, depth) do update set job_id = excluded.job_id, status = 'rating',
				failure = null, score = null, verdict = null, strengths = '{}', gaps = '{}', requirements = '[]',
				profile_hash = excluded.profile_hash, job_hash = excluded.job_hash, updated_at = now()
			where not (app.job_fits.status = 'rating' and app.job_fits.updated_at > now() - make_interval(secs => ?))
				-- A rating that finished since this request looked is current: keep it.
				and not (app.job_fits.status = 'done' and app.job_fits.profile_hash = excluded.profile_hash
					and app.job_fits.job_hash = excluded.job_hash)
			returning *`,
			user.ID, t.jobID, t.key, string(depth), profileHash, hash(t.text), staleAfter.Seconds())
		if err != nil {
			return Fit{}, err
		}
		if len(claimed) == 0 {
			rows, err := db.Select[models.JobFit](ctx,
				"select * from app.job_fits where user_id = ? and job_key = ? and depth = ?", user.ID, t.key, string(depth))
			if err != nil || len(rows) == 0 {
				return Fit{}, errors.Join(err, errors.New("fit: claim lost its row"))
			}
			return fitOf(rows[0]), nil
		}
		// Refused past the cap: the claim rolls back with it.
		if err := Cap.Spend(ctx, user); err != nil {
			return Fit{}, err
		}
		row := claimed[0]
		// Pushed once the transaction commits.
		if _, err := queue.Dispatch(ctx, Rating{FitID: row.ID, UserID: user.ID, ClaimedAt: row.UpdatedAt, Text: t.text}); err != nil {
			return Fit{}, err
		}
		return fitOf(row), nil
	})
}

// stored is the person's current done fit for the job: at depth, or a full
// one (which answers a quick question too). Nil when there is none.
func stored(ctx context.Context, userID uuid.UUID, t Target, profileHash string, depth Depth) (*Fit, error) {
	depths := pg.Strings{string(Full)}
	if depth == Quick {
		depths = append(depths, string(Quick))
	}
	rows, err := db.Select[models.JobFit](ctx, `
		select * from app.job_fits
		where user_id = ? and job_key = ? and depth = any(?) and status = 'done' and profile_hash = ? and job_hash = ?
		order by depth = 'full' desc limit 1`,
		userID, t.key, depths, profileHash, hash(t.text))
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	fit := fitOf(rows[0])
	return &fit, nil
}

// fitOf is a row as the API answers it; a rating that outlived staleAfter
// (its worker gone) reads as failed.
func fitOf(row models.JobFit) Fit {
	requirements := row.Requirements.V
	if requirements == nil {
		requirements = []Requirement{}
	}
	fit := Fit{
		ID: row.ID, JobID: row.JobID, Depth: Depth(row.Depth), Status: Status(row.Status),
		Verdict: row.Verdict, Strengths: row.Strengths, Gaps: row.Gaps, Requirements: requirements,
		UpdatedAt: row.UpdatedAt,
	}
	if row.Score != nil {
		score := int(*row.Score)
		fit.Score = &score
	}
	if row.Failure != nil {
		code := api.Code(*row.Failure)
		fit.Failure = &code
	}
	if fit.Status == StatusRating && time.Since(row.UpdatedAt) > staleAfter {
		code := api.AIFailed
		fit.Status, fit.Failure = StatusFailed, &code
	}
	return fit
}

// profileOf is the person's profile as the AI reads it (empty when none is saved).
func profileOf(ctx context.Context, userID uuid.UUID) (ai.Profile, error) {
	saved, err := profile.Find(ctx, userID)
	if err != nil || saved == nil {
		return ai.Profile{}, err
	}
	return ai.DecodeProfile(saved.Data)
}

// hashOf is what the scoring prompts see of the profile, hashed: a change
// the AI wouldn't see (contact details, a photo) keeps the score current.
func hashOf(p ai.Profile) (string, error) {
	view, err := json.Marshal(ai.Anonymized(p))
	return hash(string(view)), err
}

// hash is a SHA-256 of the parts, hex.
func hash(parts ...string) string {
	h := sha256.New()
	for _, part := range parts {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// aiFailure is an AI error as the API's code.
func aiFailure(err error) error {
	switch {
	case errors.Is(err, generate.ErrUnavailable):
		return api.Fail(api.AIUnavailable, err.Error())
	case errors.Is(err, generate.ErrFailed):
		return api.Fail(api.AIFailed, err.Error())
	case errors.Is(err, tasks.ErrInvalid):
		// The job's text is checked before; what is left is a profile without work.
		return api.Fail(api.NoWorkHistory, err.Error())
	}
	return err
}

func deref(f *Fit) Fit {
	if f == nil {
		return Fit{}
	}
	return *f
}
