// Package savedjobs is the jobs a person saved for later or dismissed (the
// extension's queue, the dashboard's Saved list). One row per job, by
// job_key: the directory job ("job:<id>"), else the page's URL key (joburl);
// saving it again updates it, e.g. saved → dismissed.
package savedjobs

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/db"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/api"
	"app/cursor"
	"app/directory"
	"app/joburl"
)

// Status is saved (kept for later) or dismissed (passed over).
type Status string

const (
	Saved     Status = "saved"
	Dismissed Status = "dismissed"
)

// Statuses are every status.
var Statuses = []Status{Saved, Dismissed}

// SavedJob is a saved or dismissed job as clients see it (SavedJob in
// packages/shared/src/contracts/saved-jobs.ts). JobID is set when the job is
// in the directory.
type SavedJob struct {
	ID        uuid.UUID  `json:"id" db:"id"`
	JobID     *uuid.UUID `json:"jobId" db:"job_id"`
	URL       string     `json:"url" db:"url"`
	Title     *string    `json:"title" db:"title"`
	Company   *string    `json:"company" db:"company"`
	Status    Status     `json:"status" db:"status"`
	CreatedAt time.Time  `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time  `json:"updatedAt" db:"updated_at"`
}

const columns = "id, job_id, url, title, company, status, created_at, updated_at"

// List is a person's saved jobs, newest first, a page at a time; status
// narrows it to one kind.
func List(ctx context.Context, userID uuid.UUID, status Status, pageCursor string, limit int) ([]SavedJob, *string, error) {
	q := db.Table("app.saved_jobs").Select("id", "job_id", "url", "title", "company", "status", "created_at", "updated_at").
		WhereEq("user_id", userID).
		WhereRaw("(job_id is null or "+directory.AccessibleRecordSQL+")", directory.AccessLimit(ctx))
	if status != "" {
		q = q.WhereEq("status", status)
	}
	after, err := cursor.Decode(pageCursor)
	if err != nil {
		return nil, nil, err
	}
	if after != nil {
		q = q.WhereRaw("(created_at, id) < (?::timestamptz, ?::uuid)", after.At, after.ID)
	}
	rows, err := q.OrderByDesc("created_at").OrderByDesc("id").Limit(limit + 1).Get[SavedJob](ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, next := cursor.Trim(rows, limit, func(r SavedJob) cursor.Key { return cursor.Key{At: r.CreatedAt, ID: r.ID} })
	return utc(rows), next, nil
}

// Input is a job page to save or dismiss. JobID, when given, must be a job in
// the directory; otherwise the job is found by URL.
type Input struct {
	URL     string
	Title   *string
	Company *string
	Status  Status
	JobID   *uuid.UUID
}

// Save saves (or dismisses) a job page, linked to the directory job by its id
// or else by URL. A row saved by its page before the job was in the
// directory becomes the job's.
func Save(ctx context.Context, userID uuid.UUID, in Input) (SavedJob, error) {
	jobID := in.JobID
	if jobID == nil {
		found, err := joburl.FindJob(ctx, in.URL)
		if err != nil {
			return SavedJob{}, err
		}
		jobID = found
	}
	if jobID != nil {
		exists, err := directory.CanOpen(ctx, *jobID)
		if err != nil {
			return SavedJob{}, err
		}
		if !exists {
			return SavedJob{}, &web.InputError{Fields: validation.Errors{{Field: "jobId", Messages: []string{"No such job"}}}}
		}
	}
	pageKey := joburl.Key(in.URL)
	key := joburl.JobKey(jobID, in.URL)

	var saved SavedJob
	save := func(ctx context.Context) error {
		if jobID != nil {
			// Saved by its page alone, and no row is the job's yet: that row becomes the job's.
			if _, err := db.Exec(ctx, `update app.saved_jobs set job_key = ?, job_id = ?
				where user_id = ? and job_key = ?
				  and not exists (select 1 from app.saved_jobs s where s.user_id = ? and s.job_key = ?)`,
				key, *jobID, userID, pageKey, userID, key); err != nil {
				return err
			}
		}
		// Fields left out keep what the row had.
		rows, err := db.Select[SavedJob](ctx, `insert into app.saved_jobs (user_id, url, url_key, job_key, status, title, company, job_id)
			values (?, ?, ?, ?, ?, ?, ?, ?)
			on conflict (user_id, job_key) do update set
				url = excluded.url, url_key = excluded.url_key, status = excluded.status, updated_at = now(),
				title = coalesce(?, app.saved_jobs.title),
				company = coalesce(?, app.saved_jobs.company),
				job_id = coalesce(excluded.job_id, app.saved_jobs.job_id)
			returning `+columns,
			userID, in.URL, pageKey, key, in.Status, in.Title, in.Company, jobID, in.Title, in.Company)
		if err != nil {
			return err
		}
		saved = rows[0]
		return nil
	}
	err := db.Transaction(ctx, save)
	if db.IsUniqueViolation(err) {
		// Another save of this job made its row between the update's check
		// and its write: once more, and the insert meets that row.
		err = db.Transaction(ctx, save)
	}
	if err != nil {
		return SavedJob{}, err
	}
	return utc([]SavedJob{saved})[0], nil
}

// Unsave removes a directory job from the person's saved jobs, by its job id
// (a jobs list knows the job, not the saved row). Not found when it wasn't
// saved.
func Unsave(ctx context.Context, userID, jobID uuid.UUID) error {
	n, err := db.Table("app.saved_jobs").WhereEq("job_id", jobID).WhereEq("user_id", userID).WhereEq("status", Saved).Delete(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return api.Fail(api.NotFound, "Saved job not found")
	}
	return nil
}

// Delete removes one of the person's rows.
func Delete(ctx context.Context, userID, id uuid.UUID) error {
	n, err := db.Table("app.saved_jobs").WhereEq("id", id).WhereEq("user_id", userID).Delete(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return api.Fail(api.NotFound, "Saved job not found")
	}
	return nil
}

func utc(rows []SavedJob) []SavedJob {
	for i := range rows {
		rows[i].CreatedAt, rows[i].UpdatedAt = rows[i].CreatedAt.UTC(), rows[i].UpdatedAt.UTC()
	}
	if rows == nil {
		return []SavedJob{}
	}
	return rows
}
