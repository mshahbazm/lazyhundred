package directory

import (
	"context"
	"time"
	"uuid"

	"go.laravel.com/db"

	"app/api"
)

// ReportReasons are why a person reports a job.
var ReportReasons = []string{"scam", "filled", "broken_link", "wrong_info", "other"}

// Report is a person's report on a job (POST /v1/jobs/{id}/report).
type Report struct {
	JobID     uuid.UUID `json:"jobId" db:"job_id"`
	Reason    string    `json:"reason" db:"reason"`
	Note      *string   `json:"note" db:"note"`
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
}

// ReportJob keeps one report per person per job: reporting again replaces
// the reason and note, and reopens it. An unknown job inserts nothing (one
// statement, no read-then-write).
func ReportJob(ctx context.Context, userID, jobID uuid.UUID, reason string, note *string) (Report, error) {
	if note != nil && *note == "" {
		note = nil
	}
	rows, err := db.Select[Report](ctx, `insert into app.job_reports (job_id, user_id, reason, note)
		select id, ?, ?, ? from app.jobs j where j.id = ? and `+AccessibleJobSQL+`
		on conflict (job_id, user_id) do update
			set reason = excluded.reason, note = excluded.note, resolved_at = null, created_at = now()
		returning job_id, reason, note, created_at`, userID, reason, note, jobID, AccessLimit(ctx))
	if err != nil {
		return Report{}, err
	}
	if len(rows) == 0 {
		return Report{}, api.Fail(api.NotFound, "No such job")
	}
	rows[0].CreatedAt = rows[0].CreatedAt.UTC()
	return rows[0], nil
}
