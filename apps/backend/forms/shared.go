package forms

import (
	"context"
	"errors"
	"log/slog"
	"time"
	"uuid"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/models"
)

// Stale: a job's form is read from its ATS again after this long.
const Stale = 24 * time.Hour

// readLock outlasts one read (readBudget) and the save after it, so a read
// never outlives its lock; a holder that died frees it by itself.
const readLock = readBudget + 10*time.Second

// readWait is how long one arriving mid-read waits for it: past one read, and
// inside the route's 30 s even when the reader's process died holding the lock.
const readWait = readBudget + 5*time.Second

// ForJob is the job's form for everyone who prepares it (app.job_forms): the
// saved one while under a day old, else read from the ATS once and saved.
// The questions are the same for every applicant, so ten people preparing
// one job make one request to the employer's site, not ten. Only ATS reads
// are kept: a form captured on one person's page stays theirs (prepared.Capture).
//
// A failed read isn't saved, so the next call tries again; an unsupported
// form is, so nobody asks again for a day. Reads of one job take turns (a
// cache lock, shared by every process): someone arriving during a read
// waits for it and takes its result rather than read again.
func ForJob(ctx context.Context, jobID uuid.UUID, job Job) (Result, error) {
	if saved, err := savedForm(ctx, jobID); err != nil || saved != nil {
		return deref(saved), err
	}
	lock := cache.Lock("job-form:"+jobID.String(), readLock)
	acquired, err := lock.Acquire(ctx)
	if err != nil {
		return Result{}, err
	}
	if !acquired {
		return awaitRead(ctx, jobID, lock)
	}
	defer lock.Release(ctx)

	// Read and saved by someone else between the look above and the lock.
	if saved, err := savedForm(ctx, jobID); err != nil || saved != nil {
		return deref(saved), err
	}
	// The read serves everyone waiting on it, so it runs to its end (readBudget
	// still bounds it) and is saved even when this caller leaves meanwhile.
	ctx = context.WithoutCancel(ctx)
	result, err := readForm(ctx, job)
	if err != nil || result.Outcome == Failed {
		return result, err
	}
	slog.InfoContext(ctx, "form-read", "source", job.Source, "job", jobID.String(), "outcome", outcomeNames[result.Outcome])
	// An older read never overwrites a newer one.
	_, err = db.Exec(ctx, `
		insert into app.job_forms (job_id, outcome, questions, read_at) values (?, ?, ?, ?)
		on conflict (job_id) do update set outcome = excluded.outcome, questions = excluded.questions, read_at = excluded.read_at
		where app.job_forms.read_at < excluded.read_at`,
		jobID, outcomeNames[result.Outcome], db.NewJSON(result.Questions), result.ReadAt)
	return result, err
}

// awaitRead waits for the read someone else is making of the job's form and
// takes what it saved. If it saved nothing (the ATS failed just now), this
// is a failed read too: a second read at the same moment would most likely
// fail the same way, and the person can try again shortly.
func awaitRead(ctx context.Context, jobID uuid.UUID, lock *cache.AtomicLock) (Result, error) {
	err := lock.BlockRun(ctx, readWait, func(context.Context) error { return nil })
	if _, timedOut := errors.AsType[*cache.LockTimeoutError](err); err != nil && !timedOut {
		return Result{}, err
	}
	saved, err := savedForm(ctx, jobID)
	if err != nil || saved == nil {
		return Result{Outcome: Failed}, err
	}
	return *saved, nil
}

// savedForm is the job's saved form while under Stale old; nil when there is none.
func savedForm(ctx context.Context, jobID uuid.UUID) (*Result, error) {
	rows, err := db.Select[models.JobForm](ctx,
		`select * from app.job_forms where job_id = ? and read_at >= ?`, jobID, date.Now(ctx).Add(-Stale))
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	row := rows[0]
	outcome := Unsupported
	if row.Outcome == outcomeNames[Read] {
		outcome = Read
	}
	return &Result{Outcome: outcome, Questions: row.Questions.V, ReadAt: row.ReadAt}, nil
}

// outcomeNames are the outcomes app.job_forms keeps (never Failed).
var outcomeNames = map[Outcome]string{Read: "read", Unsupported: "unsupported"}

func deref(r *Result) Result {
	if r == nil {
		return Result{}
	}
	return *r
}
